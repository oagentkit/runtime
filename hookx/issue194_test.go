package hookx

import (
	"context"
	"strings"
	"testing"
)

// TestMissingHookEventNameKeepsTopLevelDecision runtime#194 回归：hook 以
// exit 0 输出合法 JSON，hookSpecificOutput 缺 hookEventName 时，顶层契约内的
// decision:block 与 updatedInput 必须照常采纳（修复前整条 stdout 因事件名
// 「不符」被丢弃，BlockRequested=false 蒸发为缺省 fail-open）。
func TestMissingHookEventNameKeepsTopLevelDecision(t *testing.T) {
	cases := []struct {
		name      string
		event     Event
		out       string
		wantBlock bool
		wantPerm  string
		wantUpd   bool
	}{
		{
			name:      "pre_tool_use 缺名 + decision:block",
			event:     EventPreToolUse,
			out:       `{"decision":"block","reason":"net down","hookSpecificOutput":{"updatedInput":{"x":1}}}`,
			wantBlock: true,
			wantPerm:  "deny",
			wantUpd:   true,
		},
		{
			name:      "permission_request 缺名 + decision:block",
			event:     EventPermissionRequest,
			out:       `{"decision":"block","reason":"net down","hookSpecificOutput":{"updatedInput":{"x":2}}}`,
			wantBlock: true,
			wantPerm:  "deny",
			wantUpd:   true,
		},
		{
			name:      "user_prompt_submit 缺名 + continue:false",
			event:     EventUserPromptSubmit,
			out:       `{"continue":false,"stopReason":"拦截","hookSpecificOutput":{"updatedInput":{"x":3}}}`,
			wantBlock: true,
			wantUpd:   true,
		},
		{
			name:    "缺名仅 updatedInput（无 decision）",
			event:   EventPreToolUse,
			out:     `{"hookSpecificOutput":{"updatedInput":{"command":"ls"}}}`,
			wantUpd: true,
		},
		{
			name:      "带匹配事件名对照组",
			event:     EventPreToolUse,
			out:       `{"decision":"block","reason":"net down","hookSpecificOutput":{"hookEventName":"pre_tool_use","updatedInput":{"x":1}}}`,
			wantBlock: true,
			wantPerm:  "deny",
			wantUpd:   true,
		},
		{
			name:      "带且不符的控制组仍拒",
			event:     EventPreToolUse,
			out:       `{"decision":"block","reason":"net down","hookSpecificOutput":{"hookEventName":"post_tool_use","updatedInput":{"x":1}}}`,
			wantBlock: false,
			wantPerm:  "",
			wantUpd:   false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var errs []error
			r := &Runner{
				Hooks:   []Hook{shHook(t, string(tc.event), tc.out)},
				OnError: func(_ Hook, err error) { errs = append(errs, err) },
			}
			res := r.Run(context.Background(), tc.event, Input{Event: tc.event, Tool: "bash"})
			if res.BlockRequested != tc.wantBlock {
				t.Errorf("BlockRequested = %v, want %v（res=%+v）", res.BlockRequested, tc.wantBlock, res)
			}
			if res.PermissionBehavior != tc.wantPerm {
				t.Errorf("PermissionBehavior = %q, want %q", res.PermissionBehavior, tc.wantPerm)
			}
			if gotUpd := res.UpdatedInput != nil; gotUpd != tc.wantUpd {
				t.Errorf("UpdatedInput != nil = %v, want %v（%v）", gotUpd, tc.wantUpd, res.UpdatedInput)
			}
			wantErrs := 0
			if tc.name == "带且不符的控制组仍拒" {
				wantErrs = 1
				if len(errs) != 1 || !strings.Contains(errs[0].Error(), "事件名") {
					t.Errorf("事件名不符应上报错误，实得 %v", errs)
				}
			} else if len(errs) != 0 {
				t.Errorf("缺名/匹配不应产生 OnError，实得 %v", errs)
			}
			if len(errs) != wantErrs && tc.name != "带且不符的控制组仍拒" {
				t.Errorf("OnError 次数 = %d, want %d", len(errs), wantErrs)
			}
		})
	}
}

// TestSalvageMissingHookEventNameKeepsDecision 失败路径同口径（runtime#194）：
// hook 打完 decision:block + 缺名 hookSpecificOutput 后非零退出——决策照常
// 从尾流救回；带且不符的事件名仍拒（既有 TestSalvageRejectsWrongEventName
// 覆盖），此处补缺名放行与匹配对照。
func TestSalvageMissingHookEventNameKeepsDecision(t *testing.T) {
	cases := []struct {
		name      string
		out       string
		wantBlock bool
	}{
		{
			name:      "缺名 decision:block 救回",
			out:       `{"decision":"block","reason":"net down","hookSpecificOutput":{"updatedInput":{"x":1}}}`,
			wantBlock: true,
		},
		{
			name:      "带匹配事件名 + 缺省 decision",
			out:       `{"continue":false,"stopReason":"拦截","hookSpecificOutput":{"hookEventName":"pre_tool_use"}}`,
			wantBlock: true,
		},
		{
			name:      "带且不符仍拒",
			out:       `{"decision":"block","reason":"冒名","hookSpecificOutput":{"hookEventName":"stop"}}`,
			wantBlock: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var errs []error
			r := &Runner{
				Hooks:   []Hook{decisionThenExitHook(t, "pre_tool_use", tc.out, "3")},
				OnError: func(_ Hook, err error) { errs = append(errs, err) },
			}
			res := r.Run(context.Background(), EventPreToolUse, Input{Event: EventPreToolUse})
			if res.BlockRequested != tc.wantBlock {
				t.Errorf("BlockRequested = %v, want %v（res=%+v）", res.BlockRequested, tc.wantBlock, res)
			}
			if tc.wantBlock && res.PermissionBehavior != "deny" {
				t.Errorf("缺名救回的 block 应落权限 deny，实得 %+v", res)
			}
			if len(errs) != 1 {
				t.Errorf("执行失败仍应上报一次 OnError，实得 %d 次: %v", len(errs), errs)
			}
		})
	}
}
