package options

import (
	"context"
	"testing"
	"time"

	identity "github.com/keeptrue/sforum/apps/api/app/Models/Identity"
)

// TestNewUserGateOptionCatalog 锁 D35 两个开关的目录三件套：
// 定义存在、public（前端要解释「为什么新成员发不了附件」）、管理权限是论坛设置。
func TestNewUserGateOptionCatalog(t *testing.T) {
	for _, name := range []string{NameTrustNewUserAllowTopicCreate, NameTrustNewUserAllowAttachmentUpload} {
		definition, ok := optionDefinitionFor(name)
		if !ok {
			t.Fatalf("%s 没有 optionDefinition：写路径会按未知键拒绝，运营永远改不了", name)
		}
		if !definition.public {
			t.Fatalf("%s 不是 public：前台无法解释新人门的拒绝原因", name)
		}
		if definition.managePermission != identity.PermissionForumSettingsManage {
			t.Fatalf("%s managePermission = %q，期望论坛设置", name, definition.managePermission)
		}
	}
}

// TestNewUserGateRecommendedDefaults 锁产品默认（D35 方案 A）：
// 新成员能开主题（否则 topic_count 恒 0，只能靠回复升级）、不能传附件。
func TestNewUserGateRecommendedDefaults(t *testing.T) {
	defaults := communityPolicyRecommendedDefaults()
	cases := map[string]string{
		NameTrustNewUserAllowTopicCreate:      enabledOptionValue(true),
		NameTrustNewUserAllowAttachmentUpload: enabledOptionValue(false),
	}
	for name, want := range cases {
		if got := defaults[name]; got != want {
			t.Fatalf("%s 推荐默认 = %q，期望 %q", name, got, want)
		}
	}

	// mergeCommunityPolicyDefaults 是「缺失键回填推荐值」的唯一入口：存量站点
	// 升级时两个键在库里都不存在，走的就是它。
	values := map[string]string{}
	mergeCommunityPolicyDefaults(values)
	for name, want := range cases {
		if got := values[name]; got != want {
			t.Fatalf("merge 后 %s = %q，期望 %q", name, got, want)
		}
	}
}

// TestNewUserGateNormalization 锁归一化：两个键只接受布尔词，非法值整体拒绝
// （不是静默落默认——那会让运营以为保存成功）。
func TestNewUserGateNormalization(t *testing.T) {
	for _, name := range []string{NameTrustNewUserAllowTopicCreate, NameTrustNewUserAllowAttachmentUpload} {
		for _, value := range []string{"enabled", "disabled", "on", "off", "true", "false"} {
			if _, ok := normalizeCommunityPolicyOption(name, value); !ok {
				t.Fatalf("%s=%q 应被接受", name, value)
			}
		}
		for _, value := range []string{"", "2", "maybe", "enabled2"} {
			if _, ok := normalizeCommunityPolicyOption(name, value); ok {
				t.Fatalf("%s=%q 应被拒绝", name, value)
			}
		}
		if got, ok := normalizeCommunityPolicyOption(name, " enabled "); !ok || got != enabledOptionValue(true) {
			t.Fatalf("%s 的空白裁剪失效：got=%q ok=%v", name, got, ok)
		}
	}
}

// TestTrustPolicyReadsNewUserGate 锁读取路径：两个开关与既有六键来自同一次
// loadMap（空库 → 推荐默认），且 deprecated 的 ForbidAttachments 仍按 legacy 键填充。
func TestTrustPolicyReadsNewUserGate(t *testing.T) {
	service := NewServiceWithCacheTTL(&fakeStore{items: map[string]string{}}, time.Minute)

	policy, err := service.TrustPolicy(context.Background())
	if err != nil {
		t.Fatalf("TrustPolicy: %v", err)
	}
	if !policy.AllowTopicCreate {
		t.Fatal("默认安装下 AllowTopicCreate 必须为 true（D35 方案 A）")
	}
	if policy.AllowAttachmentUpload {
		t.Fatal("默认安装下 AllowAttachmentUpload 必须为 false（附件仍门控）")
	}
	if policy.ForbidAttachments {
		t.Fatal("deprecated 的 ForbidAttachments 默认应为 false（legacy 键默认 disabled）")
	}

	// 运营显式关闭主题门 → 读取必须跟着变（不是只认默认值）。
	store := &fakeStore{items: map[string]string{
		NameTrustNewUserAllowTopicCreate:      enabledOptionValue(false),
		NameTrustNewUserAllowAttachmentUpload: enabledOptionValue(true),
	}}
	service = NewServiceWithCacheTTL(store, time.Minute)
	policy, err = service.TrustPolicy(context.Background())
	if err != nil {
		t.Fatalf("TrustPolicy(override): %v", err)
	}
	if policy.AllowTopicCreate {
		t.Fatal("库里 allow_topic_create=disabled，读取仍是 true")
	}
	if !policy.AllowAttachmentUpload {
		t.Fatal("库里 allow_attachment_upload=enabled，读取仍是 false")
	}
}

// TestEnsureDefaultsSeedsNewUserGate 锁「恢复默认」的落库形状：缺失键回填推荐值，
// 已存在的运营值不被覆盖（恢复默认不是批量重置）。
func TestEnsureDefaultsSeedsNewUserGate(t *testing.T) {
	store := &fakeStore{items: map[string]string{
		// 运营已经改过附件门：EnsureDefaults 不得把它改回 disabled。
		NameTrustNewUserAllowAttachmentUpload: enabledOptionValue(true),
	}}
	service := NewServiceWithCacheTTL(store, time.Minute)
	if err := service.EnsureDefaults(context.Background()); err != nil {
		t.Fatalf("EnsureDefaults: %v", err)
	}
	if got := store.items[NameTrustNewUserAllowTopicCreate]; got != enabledOptionValue(true) {
		t.Fatalf("缺失键没有回填推荐值：%q", got)
	}
	if got := store.items[NameTrustNewUserAllowAttachmentUpload]; got != enabledOptionValue(true) {
		t.Fatalf("EnsureDefaults 覆盖了运营值：%q", got)
	}
}

// TestCoerceNewUserGateFallsBackToDefaults 锁写路径的兜底：非法/缺失值落推荐默认，
// 而不是留空串（空串在 isEnabledOption 里等于 disabled，会静默扣掉主题权）。
func TestCoerceNewUserGateFallsBackToDefaults(t *testing.T) {
	defaults := communityPolicyRecommendedDefaults()
	coerced := map[string]string{
		NameTrustNewUserAllowTopicCreate:      "maybe",
		NameTrustNewUserAllowAttachmentUpload: "",
	}
	coerceCommunityPolicyOptions(coerced, defaults)
	if got := coerced[NameTrustNewUserAllowTopicCreate]; got != defaults[NameTrustNewUserAllowTopicCreate] {
		t.Fatalf("非法值没有落默认：%q", got)
	}
	if got := coerced[NameTrustNewUserAllowAttachmentUpload]; got != defaults[NameTrustNewUserAllowAttachmentUpload] {
		t.Fatalf("空值没有落默认：%q", got)
	}
	if !isValidCommunityPolicyOptions(defaults) {
		t.Fatal("推荐默认值本身应通过 isValidCommunityPolicyOptions")
	}
}
