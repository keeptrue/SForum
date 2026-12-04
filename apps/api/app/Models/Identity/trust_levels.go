package identity

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// ErrTrustLevelsDisabled 表示信任等级产品面被关闭（features.trust_levels=disabled）。
//
// 它不是故障：装载方必须把它当作「未解析」处理——已挣得集合为空、限额回落到本刀
// 之前的年龄两态。identity 不 import Options / TrustLevels（D18），所以哨兵值放在
// 这里，由 TrustLevels 侧的实现返回。
var ErrTrustLevelsDisabled = errors.New("identity: trust levels disabled")

// TrustLevelSource 把「用户行为统计 + 阈值策略」折算成信任等级与已挣得权限键。
//
// 形态由 D18 固定：identity 只声明窄接口，TrustLevels 实现，bootstrap 注入。
// Identity 因此不 import TrustLevels / Badges / Options（三者都 import identity）。
//
// 未注入时（测试、CLI、部分装配路径）Actor 保持「未解析」：没有已挣得权限，
// 与信任等级功能上线之前逐字节等价。
type TrustLevelSource interface {
	// Grants 返回该用户当前的信任等级、已挣得权限键与新人基线门要扣的键。
	//
	// kind 与 createdAt 由装载方传入：两者都来自 identity 已经读过的那一行 users，
	// 再让实现自己查一遍就是同一请求读两次（R7）。
	//
	// gated 是「本次装载要从 TL0 有效权限里扣除的键」，与 level 来自同一份策略
	// 快照（D35）。它必须由实现一并给出，而不是让装载器拿等级回查一次：两次读取
	// 之间运营改开关，同一请求就会出现两个答案。TL1+ / bot / 产品关闭返回 nil。
	//
	// 键表（可门控白名单）与「谁是成员」的等级下界都留在 TrustLevels 一侧：
	// identity 不能 import 本包（D18），放在这里才不会出现第二份白名单和第二份
	// `LevelMember` 数值。装载器只负责照单扣除，并叠加「未解析 / bot / 显式 allow」
	// 三条不扣判据。
	Grants(ctx context.Context, userID int64, kind UserKind, createdAt time.Time) (level int, earned []string, gated []string, err error)
}

// resolveTrustGrants 是两个装载器（LoadActor 的池路径与 LoadEffectiveActorTx 的
// 事务路径）共用的调用点：未注入 / 产品关闭 / 读失败一律返回 ok=false。
//
// 两个 loader 必须走同一套失败姿态，否则「HTTP 路径按等级放行、插件命令路径不放行」
// 就是两个答案（D22）。失败时 gated 也必须是 nil：未解析 = 不做减法。
func resolveTrustGrants(ctx context.Context, userID int64, kind UserKind, createdAt time.Time, trust TrustLevelSource) (level int, earned, gated []string, ok bool) {
	if trust == nil {
		return 0, nil, nil, false
	}
	level, earned, gated, err := trust.Grants(ctx, userID, kind, createdAt)
	switch {
	case errors.Is(err, ErrTrustLevelsDisabled):
		// 产品面关闭：静默保持未解析（F 组判据），不写 warn。
		return 0, nil, nil, false
	case err != nil:
		slog.Warn("identity: resolve trust level failed", "userId", userID, "error", err)
		return 0, nil, nil, false
	}
	return level, earned, gated, true
}

// TrustLevelFor 返回指定用户当前的信任等级与是否已解析。
//
// 它给**展示**用（资料页等级卡），不返回任何行为计数：`like_given_count` 与
// `bookmark_count` 是刻意不公开的窥探面，而它们恰好可能是瓶颈 metric。
func (s *PostgresStore) TrustLevelFor(ctx context.Context, userID int64) (int, bool, error) {
	level, _, resolved := s.trustGateForUser(ctx, userID)
	return level, resolved, nil
}

// trustGateForUser 是「这个用户的等级 + 当前基线门」的**唯一**查询点。
//
// 两个读面共用它：资料页等级卡（TrustLevelFor）与后台用户详情
// （loadAdminUserAccess 的权限扣减）。两处各写一份 users 行查询 + resolveTrustGrants
// 就是同一份判据的两份实现——后台详情会与真实裁决分叉。
//
// 失败姿态与装载路径一致：未注入来源 / 产品关闭 / 读失败 → resolved=false（不扣）。
// 未注入来源时**不查 users 行**：那是一次无意义的往返（查询预算与关闭态相同）。
func (s *PostgresStore) trustGateForUser(ctx context.Context, userID int64) (level int, gated []string, resolved bool) {
	if s == nil || s.pool == nil || s.trustLevels == nil || userID <= 0 {
		return 0, nil, false
	}
	var createdAt time.Time
	var kindRaw string
	if err := s.pool.QueryRow(ctx, `SELECT created_at, kind FROM users WHERE id = $1`, userID).
		Scan(&createdAt, &kindRaw); err != nil {
		return 0, nil, false
	}
	kind := UserKindHuman
	if ValidUserKind(UserKind(kindRaw)) {
		kind = UserKind(kindRaw)
	}
	level, _, gated, ok := resolveTrustGrants(ctx, userID, kind, createdAt, s.trustLevels)
	if !ok {
		return 0, nil, false
	}
	return level, gated, true
}
