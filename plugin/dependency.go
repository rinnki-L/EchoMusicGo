package plugin

import (
	"fmt"
	"sort"
	"strings"
)

// Resolution 是一次依赖图解析的结果。Order 是确定性的拓扑顺序；Errors 按插件 id
// 给出不能启用/激活的原因。只有已启用（或被模拟启用）的插件参与解析；未启用的
// 已安装插件只作为「已知提供者」用于区分「未安装」与「未启用」。
type Resolution struct {
	Order  []string
	Errors map[string]string
}

// ErrorFor 返回某插件的解析错误，没有时返回空串。
func (r Resolution) ErrorFor(id string) string { return r.Errors[id] }

// DependencyError 是依赖图拒绝安装/启用的错误。
type DependencyError struct {
	PluginID string
	Message  string
}

func (e *DependencyError) Error() string {
	return fmt.Sprintf("plugin: 插件 %s 依赖校验失败：%s", e.PluginID, e.Message)
}

// DependentsError 表示插件仍被其他已启用插件依赖，不能停用或卸载。
type DependentsError struct {
	PluginID   string
	Dependents []string
	Action     string
}

func (e *DependentsError) Error() string {
	action := e.Action
	if action == "" {
		action = "停用"
	}
	return fmt.Sprintf("plugin: 无法%s插件 %s：仍被已启用插件依赖：%s",
		action, e.PluginID, strings.Join(e.Dependents, ", "))
}

// ResolveDependencies 对已启用插件做依赖/冲突/加载顺序解析。
//
// 语义与上游 PluginDependencyGraph 对齐：
//   - 必需依赖必须已启用且版本满足约束；缺失/未启用/版本不符都是错误；
//   - 可选依赖只在对应插件已启用时参与版本约束，缺失不阻断；
//   - conflicts 只在双方都启用且版本命中时判冲突，双方都报错；
//   - loadAfter/loadBefore 只加排序边，不授予能力；
//   - 结果按 id 字典序稳定，便于 UI 与测试复现。
func ResolveDependencies(manifests []Manifest, enabled map[string]bool) Resolution {
	result := Resolution{Errors: map[string]string{}}
	known := map[string]Manifest{}
	nodes := map[string]Manifest{}
	duplicate := map[string]bool{}
	for _, manifest := range manifests {
		if manifest.ID == "" {
			continue
		}
		if _, exists := known[manifest.ID]; exists {
			duplicate[manifest.ID] = true
		}
		known[manifest.ID] = manifest
		if !enabled[manifest.ID] {
			continue
		}
		if _, exists := nodes[manifest.ID]; exists {
			result.Errors[manifest.ID] = "重复的插件 ID：" + manifest.ID
		}
		nodes[manifest.ID] = manifest
	}

	predecessors := map[string]map[string]bool{}
	requirements := map[string]map[string]bool{}
	nodeIDs := sortedKeys(nodes)
	for _, id := range nodeIDs {
		if duplicate[id] {
			result.Errors[id] = "重复的插件 ID：" + id
			continue
		}
		node := nodes[id]
		dependencies := make(map[string]string, len(node.Dependencies)+len(node.OptionalDependencies))
		for dep, constraint := range node.Dependencies {
			dependencies[dep] = constraint
		}
		for dep, constraint := range node.OptionalDependencies {
			if enabled[dep] {
				dependencies[dep] = constraint
			}
		}
		depIDs := sortedKeys(dependencies)
		for _, dep := range depIDs {
			constraint := dependencies[dep]
			if _, installed := known[dep]; !installed {
				result.Errors[id] = fmt.Sprintf("缺少依赖插件 %s（%s）", dep, constraint)
				continue
			}
			providerNode, active := nodes[dep]
			if !active {
				result.Errors[id] = fmt.Sprintf("需要启用依赖插件 %s（%s）", dep, constraint)
				continue
			}
			if !VersionMatches(constraint, providerNode.Version) {
				result.Errors[id] = fmt.Sprintf("依赖 %s 要求 %s，已安装 %s", dep, constraint, providerNode.Version)
				continue
			}
			addEdge(predecessors, id, dep)
			addRequirement(requirements, id, dep)
		}
		conflictIDs := sortedKeys(node.Conflicts)
		for _, conflict := range conflictIDs {
			other, active := nodes[conflict]
			if !active || !VersionMatches(node.Conflicts[conflict], other.Version) {
				continue
			}
			message := fmt.Sprintf("插件冲突：%s 与 %s", id, conflict)
			result.Errors[id] = message
			result.Errors[conflict] = message
		}
		for _, after := range node.LoadAfter {
			if _, ok := nodes[after]; ok {
				addEdge(predecessors, id, after)
			}
		}
		for _, before := range node.LoadBefore {
			if _, ok := nodes[before]; ok {
				addEdge(predecessors, before, id)
			}
		}
	}

	remaining := map[string]bool{}
	for id := range nodes {
		remaining[id] = true
	}
	for len(remaining) > 0 {
		candidates := sortedKeys(remaining)
		progressed := false
		for _, id := range candidates {
			pending := false
			for dep := range predecessors[id] {
				if remaining[dep] {
					pending = true
					break
				}
			}
			if pending {
				continue
			}
			for dep := range requirements[id] {
				if message := result.Errors[dep]; message != "" && result.Errors[id] == "" {
					result.Errors[id] = fmt.Sprintf("依赖 %s 不可用：%s", dep, message)
				}
			}
			delete(remaining, id)
			result.Order = append(result.Order, id)
			progressed = true
		}
		if progressed {
			continue
		}
		cycle := sortedKeys(remaining)
		message := "插件依赖或加载顺序存在循环：" + strings.Join(cycle, " → ")
		for _, id := range cycle {
			result.Errors[id] = message
		}
		break
	}
	return result
}

func addEdge(edges map[string]map[string]bool, from, to string) {
	if edges[from] == nil {
		edges[from] = map[string]bool{}
	}
	edges[from][to] = true
}

func addRequirement(requirements map[string]map[string]bool, id, dep string) {
	if requirements[id] == nil {
		requirements[id] = map[string]bool{}
	}
	requirements[id][dep] = true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
