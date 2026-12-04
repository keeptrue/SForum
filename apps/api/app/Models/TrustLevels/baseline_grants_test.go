package trustlevels_test

import (
	"slices"
	"strings"
	"testing"

	trustlevels "github.com/keeptrue/sforum/apps/api/app/Models/TrustLevels"
)

// TestGatedPermissionsDerivation 是 D35 的核心判据：门控集合由两个运营开关派生，
// 不再是代码常量。四个组合逐一钉死（期望值写死在测试里，不用实现反推自己）。
func TestGatedPermissionsDerivation(t *testing.T) {
	base := trustlevels.DefaultPolicy()
	cases := []struct {
		name                 string
		allowTopic           bool
		allowAttachment      bool
		wantGatedPermissions []string
	}{
		{name: "默认：主题开/附件关", allowTopic: true, allowAttachment: false, wantGatedPermissions: []string{"attachment.upload"}},
		{name: "全关：两键都扣", allowTopic: false, allowAttachment: false, wantGatedPermissions: []string{"topic.create", "attachment.upload"}},
		{name: "只开附件：主题仍扣", allowTopic: false, allowAttachment: true, wantGatedPermissions: []string{"topic.create"}},
		{name: "全开：不扣任何键", allowTopic: true, allowAttachment: true, wantGatedPermissions: []string{}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			policy := base
			policy.NewUserAllowTopicCreate = testCase.allowTopic
			policy.NewUserAllowAttachmentUpload = testCase.allowAttachment
			got := policy.GatedPermissions()
			if !slices.Equal(got, testCase.wantGatedPermissions) {
				t.Fatalf("GatedPermissions() = %v，期望 %v", got, testCase.wantGatedPermissions)
			}
		})
	}
}

// TestDefaultPolicyGatesAttachmentOnly 锁产品默认（D35 方案 A）：默认安装下新成员
// 能开主题、不能传附件。这条与 Options 的推荐默认必须同向——两处默认漂移就是
// 「配置页写着开、实际行为是关」。
func TestDefaultPolicyGatesAttachmentOnly(t *testing.T) {
	if got, want := trustlevels.DefaultPolicy().GatedPermissions(), []string{"attachment.upload"}; !slices.Equal(got, want) {
		t.Fatalf("DefaultPolicy().GatedPermissions() = %v，期望 %v", got, want)
	}
}

// TestGatedPermissionsIsWhitelistSubset 锁安全边界：门控集合永远是「可门控白名单」
// 的子集，且 post.create 连候选都不是（TL0 失去回复权 → comment_count 恒 0 →
// 永远升不到 TL1，D34 §1 死锁）。
func TestGatedPermissionsIsWhitelistSubset(t *testing.T) {
	whitelist := trustlevels.BaselineGrants()
	if slices.Contains(whitelist, "post.create") {
		t.Fatal("post.create 进了可门控白名单：新用户会被锁死在 TL0（D34 §1）")
	}
	for _, topic := range []bool{false, true} {
		for _, attachment := range []bool{false, true} {
			policy := trustlevels.DefaultPolicy()
			policy.NewUserAllowTopicCreate = topic
			policy.NewUserAllowAttachmentUpload = attachment
			for _, key := range policy.GatedPermissions() {
				if !slices.Contains(whitelist, key) {
					t.Fatalf("门控键 %q 不在白名单 %v 里（安全边界被突破）", key, whitelist)
				}
				if key == "post.create" {
					t.Fatal("post.create 被门控了：TL0 将无法回复（D34 §1 死锁）")
				}
			}
		}
	}
}

// TestGatedPermissionsOrderStable 锁顺序：先 topic.create 后 attachment.upload。
// 这个顺序直接投影到公开读面的 baselinePermissions，是契约观感的一部分。
func TestGatedPermissionsOrderStable(t *testing.T) {
	policy := trustlevels.DefaultPolicy()
	policy.NewUserAllowTopicCreate = false
	policy.NewUserAllowAttachmentUpload = false
	if got, want := policy.GatedPermissions(), []string{"topic.create", "attachment.upload"}; !slices.Equal(got, want) {
		t.Fatalf("门控顺序 = %v，期望 %v", got, want)
	}
	// 空集必须是 `[]string{}` 而不是 nil：公开读面直接投影它，null 会让前端炸掉。
	if got := trustlevels.DefaultPolicy().GatedPermissions(); got == nil {
		t.Fatal("全开门控集合是 nil，期望空切片")
	}
}

// TestGateSwitchesAreNotPartOfTrustLevelsJSON 锁单一真相：两个开关**不进**
// trust.levels JSON。TL0 不在 tiers 里，门的唯一来源是 options 的
// trust.new_user.allow_*；写进 JSON 就是第二份真相。
func TestGateSwitchesAreNotPartOfTrustLevelsJSON(t *testing.T) {
	bothOff := trustlevels.DefaultPolicy()
	bothOff.NewUserAllowTopicCreate = false
	bothOff.NewUserAllowAttachmentUpload = false
	bothOn := trustlevels.DefaultPolicy()
	bothOn.NewUserAllowAttachmentUpload = true

	encodedOff, err := trustlevels.EncodeConfig(bothOff)
	if err != nil {
		t.Fatalf("EncodeConfig(bothOff): %v", err)
	}
	encodedOn, err := trustlevels.EncodeConfig(bothOn)
	if err != nil {
		t.Fatalf("EncodeConfig(bothOn): %v", err)
	}
	if encodedOff != encodedOn {
		t.Fatalf("开关改变了 trust.levels 的编码结果（说明它们被写进了 JSON）：\n%v\n%v", encodedOff, encodedOn)
	}
	for _, needle := range []string{"allow_topic_create", "allow_attachment_upload", "newUserAllow"} {
		if strings.Contains(encodedOff, needle) {
			t.Fatalf("trust.levels JSON 里出现 %q：门的单一真相必须是 options", needle)
		}
	}

	// 解码也不得从 JSON 里读回开关：解码结果只带推荐默认。
	decoded, err := trustlevels.DecodeConfig(encodedOff)
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	defaults := trustlevels.DefaultPolicy()
	if decoded.NewUserAllowTopicCreate != defaults.NewUserAllowTopicCreate ||
		decoded.NewUserAllowAttachmentUpload != defaults.NewUserAllowAttachmentUpload {
		t.Fatalf("DecodeConfig 改动了开关（应保留推荐默认）：topic=%v attachment=%v",
			decoded.NewUserAllowTopicCreate, decoded.NewUserAllowAttachmentUpload)
	}
}
