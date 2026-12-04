package identity

import (
	"slices"
	"testing"
)

// TestDeductBaselineGrantsFourExemptions 锁 D35 的四条「不扣」判据。
//
// 四条缺任何一条都会造成真实伤害：
//   - 未解析（产品关闭 / 读失败）还扣 → 关闭信任等级反而剥夺了权限；
//   - bot 还扣 → AI 回复突然失去发主题/传附件能力；
//   - 显式 allow 还扣 → 运营「手动放开某人」被静默推翻；
//   - TL1+ 还扣 → 一过新人仍然被扣，门永远关着。
func TestDeductBaselineGrantsFourExemptions(t *testing.T) {
	bothKeys := func() map[string]bool {
		return map[string]bool{"topic.create": true, "attachment.upload": true}
	}

	t.Run("未解析不扣", func(t *testing.T) {
		permissions := bothKeys()
		deducted, _ := applyTrustGrants(trustGrantState{
			Level:       0,
			Resolved:    false,
			Kind:        UserKindHuman,
			Gated:       []string{"topic.create", "attachment.upload"},
			Permissions: permissions,
		})
		if len(deducted) != 0 {
			t.Fatalf("未解析仍扣了 %v", deducted)
		}
		if len(permissions) != 2 {
			t.Fatalf("未解析路径改了权限集：%v", permissions)
		}
	})

	t.Run("bot 不扣", func(t *testing.T) {
		permissions := bothKeys()
		deducted, _ := applyTrustGrants(trustGrantState{
			Level:       0,
			Resolved:    true,
			Kind:        UserKindBot,
			Gated:       []string{"topic.create", "attachment.upload"},
			Permissions: permissions,
		})
		if len(deducted) != 0 {
			t.Fatalf("bot 被扣了 %v", deducted)
		}
		if len(permissions) != 2 {
			t.Fatalf("bot 路径改了权限集：%v", permissions)
		}
	})

	t.Run("显式 allow 不扣", func(t *testing.T) {
		permissions := bothKeys()
		deducted, _ := applyTrustGrants(trustGrantState{
			Level:         0,
			Resolved:      true,
			Kind:          UserKindHuman,
			Gated:         []string{"topic.create", "attachment.upload"},
			Permissions:   permissions,
			AllowOverride: map[string]bool{"topic.create": true},
		})
		if !slices.Equal(deducted, []string{"attachment.upload"}) {
			t.Fatalf("deducted = %v，期望只有 attachment.upload（allow 的键必须豁免）", deducted)
		}
		if !permissions["topic.create"] {
			t.Fatal("显式 allow 的 topic.create 被扣掉了：运营的手动放权被静默推翻")
		}
		if permissions["attachment.upload"] {
			t.Fatal("没被 allow 的 attachment.upload 应被扣除（否则整条门失效）")
		}
	})

	t.Run("TL1+ 不扣", func(t *testing.T) {
		permissions := bothKeys()
		deducted, _ := applyTrustGrants(trustGrantState{
			Level:       1,
			Resolved:    true,
			Kind:        UserKindHuman,
			Gated:       nil, // Resolver 在 rank ≥ 1 时返回 nil
			Permissions: permissions,
		})
		if len(deducted) != 0 {
			t.Fatalf("TL1 仍被扣了 %v", deducted)
		}
		if len(permissions) != 2 {
			t.Fatalf("TL1 路径改了权限集：%v", permissions)
		}
	})
}

// TestDeductBaselineGrantsOnlyTouchesGatedKeys 锁「按单扣除」：gated 之外的基线键
// 一个都不能动。默认口径下 topic.create 保留、attachment.upload 扣除，就是这一条。
func TestDeductBaselineGrantsOnlyTouchesGatedKeys(t *testing.T) {
	permissions := map[string]bool{
		"topic.create":      true,
		"attachment.upload": true,
		"post.create":       true,
		"attachment.read":   true,
	}
	deducted, _ := applyTrustGrants(trustGrantState{
		Level:       0,
		Resolved:    true,
		Kind:        UserKindHuman,
		Gated:       []string{"attachment.upload"},
		Permissions: permissions,
	})
	if !slices.Equal(deducted, []string{"attachment.upload"}) {
		t.Fatalf("deducted = %v，期望只有 attachment.upload", deducted)
	}
	for _, key := range []string{"topic.create", "post.create", "attachment.read"} {
		if !permissions[key] {
			t.Fatalf("门控之外的键 %q 被扣掉了", key)
		}
	}
	if permissions["attachment.upload"] {
		t.Fatal("gated 的 attachment.upload 没被扣")
	}
}

// TestWithoutGatedPermissionsSkipsAllow 锁后台详情的修谎路径（D35）：
// 详情页显示的生效权限必须与真实裁决一致，且 allow 覆盖优先。
func TestWithoutGatedPermissionsSkipsAllow(t *testing.T) {
	permissions := []string{"attachment.upload", "post.create", "topic.create"}

	got := withoutGatedPermissions(permissions, []string{"topic.create", "attachment.upload"}, []string{"topic.create"})
	if want := []string{"post.create", "topic.create"}; !slices.Equal(got, want) {
		t.Fatalf("withoutGatedPermissions = %v，期望 %v（allow 的 topic.create 保留）", got, want)
	}
	// 顺序保持入参：后台 UI 与既有测试都按排序后的集合断言。
	if !slices.IsSorted(got) {
		t.Fatalf("结果顺序被打乱：%v", got)
	}
	// 没有 gated / 没有命中时原样返回（不重建切片）。
	if got := withoutGatedPermissions(permissions, nil, nil); !slices.Equal(got, permissions) {
		t.Fatalf("空 gated 改动了权限集：%v", got)
	}
	// 全部命中且无 allow → 空切片（不是 nil），JSON 里必须是 `[]`。
	if got := withoutGatedPermissions([]string{"topic.create"}, []string{"topic.create"}, nil); got == nil || len(got) != 0 {
		t.Fatalf("全扣结果 = %#v，期望非 nil 空切片", got)
	}
}
