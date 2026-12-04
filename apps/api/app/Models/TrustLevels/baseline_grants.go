package trustlevels

import "slices"

// baselineGrants 是「可门控键白名单」（D35）：**只有**这些键允许被新人基线门扣除。
//
// 这是安全边界，不是产品配置：
//   - 实际门控集合永远是本表的**子集**：`Policy.GatedPermissions()` 只能从本表里挑，
//     挑不掉表外的键；
//   - `post.create` **永不可**进本表。TL0 若失去回复权，comment_count 恒 0，
//     就永远升不到 TL1（D34 §1 死锁）。它连候选都不是，不只是「默认开着」。
//
// 与 `earnableWhitelist` 是两张表，**不要合并**：那张表回答「哪些键允许被等级授予」，
// 本表回答「哪些键允许被新人门扣除」。两条边界不同向——`post.create` 可以在前者里，
// 在后者里永远不合法。
//
// 顺序是公开读面 `baselinePermissions` 的下发顺序，也是测试断言顺序：先
// topic.create 后 attachment.upload。改顺序等于改契约观感，没有理由就别动。
var baselineGrants = []string{
	"topic.create",
	"attachment.upload",
}

// BaselineGrants 返回**可门控**键的白名单（副本）。调用方不得原地修改。
//
// 它回答「允许被扣什么」，不回答「现在扣什么」——后者是
// `Policy.GatedPermissions()`，由 options 的 trust.new_user.allow_* 决定。
func BaselineGrants() []string {
	return slices.Clone(baselineGrants)
}
