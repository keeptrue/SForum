package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var ErrActorInactive = errors.New("identity: actor is missing or inactive")

type UserAuthorityPairLock struct {
	ActorExists  bool
	TargetExists bool
}

// LockUserAuthorityPairTx serializes actor and target authority changes in a
// stable order. Missing rows are reported only after the caller has rechecked
// the actor, so a stale or revoked actor cannot probe target existence.
func LockUserAuthorityPairTx(
	ctx context.Context,
	tx pgx.Tx,
	actorUserID int64,
	targetUserID int64,
) (UserAuthorityPairLock, error) {
	if ctx == nil || tx == nil || actorUserID <= 0 || targetUserID <= 0 {
		return UserAuthorityPairLock{}, ErrInvalidUserUpdate
	}
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM users
		WHERE id = $1 OR id = $2
		ORDER BY id
		FOR UPDATE
	`, actorUserID, targetUserID)
	if err != nil {
		return UserAuthorityPairLock{}, fmt.Errorf("lock user authority pair: %w", err)
	}
	defer rows.Close()

	result := UserAuthorityPairLock{}
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return UserAuthorityPairLock{}, fmt.Errorf("scan user authority pair: %w", err)
		}
		if userID == actorUserID {
			result.ActorExists = true
		}
		if userID == targetUserID {
			result.TargetExists = true
		}
	}
	if err := rows.Err(); err != nil {
		return UserAuthorityPairLock{}, fmt.Errorf("iterate user authority pair: %w", err)
	}
	return result, nil
}

func loadAuthorizedAdminActorTx(
	ctx context.Context,
	tx pgx.Tx,
	pair UserAuthorityPairLock,
	actorUserID int64,
	permission string,
	trust TrustLevelSource,
) (Actor, error) {
	if !pair.ActorExists {
		return Actor{}, ErrPermissionDenied
	}
	actor, err := LoadEffectiveActorTx(ctx, tx, actorUserID, trust)
	if errors.Is(err, ErrActorInactive) {
		return Actor{}, ErrPermissionDenied
	}
	if err != nil {
		return Actor{}, err
	}
	if !actor.Can(permission) {
		return Actor{}, ErrPermissionDenied
	}
	return actor, nil
}

func userHasAssignedRoleTx(ctx context.Context, tx pgx.Tx, userID int64, roleKey string) (bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT roles.key
		FROM user_roles
		JOIN roles ON roles.id = user_roles.role_id
		WHERE user_roles.user_id = $1 AND roles.key = $2
		FOR SHARE OF user_roles, roles
	`, userID, roleKey)
	if err != nil {
		return false, fmt.Errorf("load assigned user role: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return false, fmt.Errorf("iterate assigned user role: %w", err)
		}
		return false, nil
	}
	var found string
	if err := rows.Scan(&found); err != nil {
		return false, fmt.Errorf("scan assigned user role: %w", err)
	}
	return found == roleKey, nil
}

// LoadEffectiveActorTx resolves current Host RBAC inside the caller's
// transaction. Consumers must not authorize from a session or preflight copy
// when the protected effect is committed later in this transaction.
func LoadEffectiveActorTx(ctx context.Context, tx pgx.Tx, userID int64, trust TrustLevelSource) (Actor, error) {
	if ctx == nil || tx == nil || userID <= 0 {
		return Actor{}, ErrActorInactive
	}
	actor := Actor{ID: userID, Permissions: make(map[string]bool)}
	var kindRaw string
	if err := tx.QueryRow(ctx, `
		SELECT status, kind, created_at
		FROM users
		WHERE id = $1
		FOR SHARE
	`, userID).Scan(&actor.Status, &kindRaw, &actor.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Actor{}, ErrActorInactive
		}
		return Actor{}, fmt.Errorf("load effective actor: %w", err)
	}
	if !actor.IsActive() {
		return Actor{}, ErrActorInactive
	}
	actor.Kind = UserKindHuman
	if ValidUserKind(UserKind(kindRaw)) {
		actor.Kind = UserKind(kindRaw)
	}

	roleRows, err := tx.Query(ctx, `
		SELECT roles.key
		FROM user_roles
		JOIN roles ON roles.id = user_roles.role_id
		WHERE user_roles.user_id = $1 AND roles.is_enabled = TRUE
		ORDER BY roles.key
		FOR SHARE OF user_roles, roles
	`, userID)
	if err != nil {
		return Actor{}, fmt.Errorf("load effective actor roles: %w", err)
	}
	for roleRows.Next() {
		var roleKey string
		if err := roleRows.Scan(&roleKey); err != nil {
			roleRows.Close()
			return Actor{}, fmt.Errorf("scan effective actor role: %w", err)
		}
		actor.RoleKeys = append(actor.RoleKeys, roleKey)
	}
	if err := roleRows.Err(); err != nil {
		roleRows.Close()
		return Actor{}, fmt.Errorf("iterate effective actor roles: %w", err)
	}
	roleRows.Close()

	permissionRows, err := tx.Query(ctx, `
		SELECT permissions.key
		FROM user_roles
		JOIN roles ON roles.id = user_roles.role_id
		JOIN role_permissions ON role_permissions.role_id = roles.id
		JOIN permissions ON permissions.key = role_permissions.permission_key
		WHERE user_roles.user_id = $1 AND roles.is_enabled = TRUE
		FOR SHARE OF user_roles, roles, role_permissions, permissions
	`, userID)
	if err != nil {
		return Actor{}, fmt.Errorf("load effective actor permissions: %w", err)
	}
	for permissionRows.Next() {
		var permission string
		if err := permissionRows.Scan(&permission); err != nil {
			permissionRows.Close()
			return Actor{}, fmt.Errorf("scan effective actor permission: %w", err)
		}
		actor.Permissions[permission] = true
	}
	if err := permissionRows.Err(); err != nil {
		permissionRows.Close()
		return Actor{}, fmt.Errorf("iterate effective actor permissions: %w", err)
	}
	permissionRows.Close()

	overrideRows, err := tx.Query(ctx, `
		SELECT permission_key, effect
		FROM user_permission_overrides
		WHERE user_id = $1
		FOR SHARE
	`, userID)
	if err != nil {
		return Actor{}, fmt.Errorf("load effective actor permission overrides: %w", err)
	}
	denied := make(map[string]bool)
	// allowed 与 denied 同源：同一批 override 行，多记一份 allow 键给减法门豁免用
	// （Z3-b″ 第 4 条）。这里不额外查库，行本来就要读。
	allowed := make(map[string]bool)
	for overrideRows.Next() {
		var permission, effect string
		if err := overrideRows.Scan(&permission, &effect); err != nil {
			overrideRows.Close()
			return Actor{}, fmt.Errorf("scan effective actor permission override: %w", err)
		}
		if effect == "allow" {
			actor.Permissions[permission] = true
			allowed[permission] = true
		} else if effect == "deny" {
			denied[permission] = true
		}
	}
	if err := overrideRows.Err(); err != nil {
		overrideRows.Close()
		return Actor{}, fmt.Errorf("iterate effective actor permission overrides: %w", err)
	}
	overrideRows.Close()
	// deny 必须在 override 行全部读完之后统一落成显式 false。这条路径不做父→子展开，
	// 但 Can() 会做父权限回退：删键会让「角色授予 settings.manage + 覆盖 deny
	// settings.mail.manage」重新放行（P1-1）。事务装载服务注册/改密等身份写流程，
	// 漏在这里等于让那些流程绕过 deny。
	applyDenied(actor.Permissions, denied)

	// 信任等级已挣得来源与基线扣减：与 LoadActor 走同一处实现（applyTrustGrants），
	// 同一套失败姿态（D22）。
	//
	// created_at 必须在这里读出来（本刀修复）：它同时喂账龄闸与新人阶梯，漏读会让
	// 事务路径的每个账号都被当成「账龄无限长」→ 永远不低于 TL1 → 与 HTTP 路径
	// 对同一个 TL0 用户给出两个答案。
	//
	// 注意这里**不做**父→子展开——那是这个 loader 的既有缺口（extension.manage
	// 持有者在插件命令路径今天就被误拒），修它会改变既有授权行为，超出本刀范围。
	// 因此跨 loader 的一致性只保证「权限键集合相等」，不保证完整有效集相等。
	if level, granted, gated, ok := resolveTrustGrants(ctx, userID, actor.Kind, actor.CreatedAt, trust); ok {
		actor.TrustLevel = level
		actor.TrustLevelResolved = true
		_, actor.Earned = applyActorTrustGrants(&actor, level, granted, gated, allowed, denied)
	}
	return actor, nil
}
