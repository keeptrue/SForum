package identity

import (
	"context"
	"slices"
	"testing"
	"time"
)

// gatedTrustSource 直接给出「等级 + 门控键」，绕开 TrustLevels。
//
// 内部测试包不能 import trustlevels（它 import identity，会形成 import cycle），
// 而后台详情只消费 level 与 gated 两个值——这正是接口收敛后的最小依赖。
type gatedTrustSource struct {
	level int
	gated []string
}

func (s gatedTrustSource) Grants(context.Context, int64, UserKind, time.Time) (int, []string, []string, error) {
	return s.level, nil, s.gated, nil
}

// TestAdminUserDetailDeductsGatedBaselinePermissions 是 D35 的「后台详情不说谎」证据。
//
// 后台用户详情显示的是**生效中的权限**。基线门在装载期扣键，详情不扣就会显示
// 「他明明能传附件」而实际 403——与 P1-1 的 deny 展开同一种错误：展示与裁决分叉。
//
// 三条断言：
//  1. 被门控的 attachment.upload 不出现；
//  2. 未被门控的 topic.create / post.create 照常出现（不能一扣全扣）；
//  3. 显式 allow 覆盖的键即使被门控也出现（运营手动放权优先）。
func TestAdminUserDetailDeductsGatedBaselinePermissions(t *testing.T) {
	fixture := newIdentityPersistencePGFixture(t)
	ctx, cancel := context.WithTimeout(fixture.ctx, 30*time.Second)
	t.Cleanup(cancel)

	// 这个 fixture 是**手写最小 schema**（见 seedIdentityPersistenceTestBaseTables）：
	// `permissions` 只有 topic.create / role.manage 两行，member 也没有任何
	// role_permissions。所以三个键与 member 的授权必须在这里显式补齐——照抄生产迁移
	// 种子会让本测试在隔离库里读到空候选集，断言就变成「空集也通过」的自证。
	var userID int64
	if err := fixture.pool.QueryRow(ctx, `
		INSERT INTO users (username, username_lower, email, email_lower, display_name, locale, status)
		VALUES ('gate_detail', 'gate_detail', 'gate_detail@example.test', 'gate_detail@example.test',
		        'Gate Detail', 'zh-CN', 'active')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("insert gate detail user: %v", err)
	}
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO permissions (key, module, description) VALUES
		  ('post.create', 'forum', 'Create posts'),
		  ('attachment.upload', 'attachments', 'Upload attachments')
		ON CONFLICT (key) DO NOTHING
	`); err != nil {
		t.Fatalf("seed permissions: %v", err)
	}
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE key = 'member'
	`, userID); err != nil {
		t.Fatalf("assign member role: %v", err)
	}
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO role_permissions (role_id, permission_key)
		SELECT roles.id, keys.key
		FROM roles
		CROSS JOIN (VALUES ('topic.create'), ('post.create'), ('attachment.upload')) AS keys(key)
		WHERE roles.key = 'member'
		ON CONFLICT DO NOTHING
	`); err != nil {
		t.Fatalf("seed member role permissions: %v", err)
	}

	store := NewPostgresStore(fixture.pool).
		WithTrustLevelSource(gatedTrustSource{level: 0, gated: []string{PermissionAttachmentUpload}})

	readDetail := func() []string {
		t.Helper()
		detail := &AdminUserDetail{AdminUserSummary: AdminUserSummary{ID: userID}}
		if err := store.loadAdminUserAccess(ctx, detail); err != nil {
			t.Fatalf("loadAdminUserAccess: %v", err)
		}
		return detail.Permissions
	}

	permissions := readDetail()
	if slices.Contains(permissions, PermissionAttachmentUpload) {
		t.Fatalf("后台详情仍显示被门控的 attachment.upload：%v", permissions)
	}
	for _, key := range []string{PermissionTopicCreate, PermissionPostCreate} {
		if !slices.Contains(permissions, key) {
			t.Fatalf("未被门控的 %q 也被扣掉了：%v", key, permissions)
		}
	}

	// allow 覆盖优先：运营手动放开之后，详情必须重新显示该键。
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO user_permission_overrides (user_id, permission_key, effect)
		VALUES ($1, $2, 'allow')
	`, userID, PermissionAttachmentUpload); err != nil {
		t.Fatalf("insert allow override: %v", err)
	}
	permissions = readDetail()
	if !slices.Contains(permissions, PermissionAttachmentUpload) {
		t.Fatalf("显式 allow 的 attachment.upload 仍被扣：%v", permissions)
	}
}
