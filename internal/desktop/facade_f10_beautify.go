package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/llm"
	"github.com/sjzsdu/tongstock/internal/llm/openai"
	"github.com/sjzsdu/tongstock/pkg/f10beautify"
)

// The AI beautification of an F10 column: the panel asks for it, the
// facade runs it and keeps what came out.
//
// The facade carries no business rule of its own here: the prompt and the
// check of the answer live in f10_beautify.go, and the page renders what
// the check let through.

// F10BeautifyService is what the F10 panel asks for the beautification of
// a column. It is optional: a panel without it shows the button and says
// why the column cannot be beautified.
type F10BeautifyService interface {
	// F10Beautify asks the model for a plan of the column, checks the plan
	// against the column, and keeps what passed.
	//
	// The content is the column as the page has it: the model reads the
	// same text the reader reads, so the plan belongs to what is on the
	// page.
	F10Beautify(ctx context.Context, code, block string, content CompanyContentView) (F10BeautifyResult, error)
	// F10BeautifySaved reads back the plan which was kept for a column.
	F10BeautifySaved(code, block string) (F10BeautifySaved, error)
}

// f10BeautifyTimeout bounds one call to the model.
const f10BeautifyTimeout = 90 * time.Second

// F10Beautify asks the model for a plan of a column, checks the plan
// against the column, and keeps what passed.
func (f *Facade) F10Beautify(ctx context.Context, code, block string, content CompanyContentView) (F10BeautifyResult, error) {
	result, err := f.beautifyColumn(ctx, code, block, content)
	if err != nil {
		return F10BeautifyResult{}, err
	}
	if err := f.keepF10Beautify(code, block, result); err != nil {
		// Not being able to keep the plan does not undo this
		// beautification: the reader sees it now, and the page says that
		// it will not be there next time.
		result.View.Warnings = append(result.View.Warnings, "结果没有保存到本地："+err.Error())
	}
	return result, nil
}

// beautifyColumn asks the model for a plan of a column which has been read,
// and checks the plan against it.
func (f *Facade) beautifyColumn(ctx context.Context, code, block string, content CompanyContentView) (F10BeautifyResult, error) {
	provider, err := f.aiProvider()
	if err != nil {
		return F10BeautifyResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, f10BeautifyTimeout)
	defer cancel()
	resp, err := provider.Complete(ctx, llm.Request{
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: f10BeautifySystemPrompt},
			{Role: llm.RoleUser, Content: f10BeautifyUserPrompt(code, block, content.Text, content.Sections)},
		},
		Model:   strings.TrimSpace(f.cfg.Agent.Model),
		Timeout: f10BeautifyTimeout,
	})
	if err != nil {
		return F10BeautifyResult{}, fmt.Errorf("AI 美化失败：%w", err)
	}
	view, err := parseF10Beautify(resp.Text, content.Text, content.Sections)
	if err != nil {
		return F10BeautifyResult{}, err
	}
	view.Block = block
	return F10BeautifyResult{
		View:       view,
		SourceHash: f10SourceHash(content.Text),
		Model:      strings.TrimSpace(f.cfg.Agent.Model),
	}, nil
}

// F10BeautifySaved reads back the plan which was kept for a column: the
// reader finds it again after the app is closed.
func (f *Facade) F10BeautifySaved(code, block string) (F10BeautifySaved, error) {
	if f.f10beauty == nil {
		return F10BeautifySaved{}, nil
	}
	rec, ok, err := f.f10beauty.Get(code, block)
	if err != nil {
		return F10BeautifySaved{}, err
	}
	if !ok {
		return F10BeautifySaved{}, nil
	}
	view, err := f10BeautifyPlanFromJSON(rec.Plan)
	if err != nil {
		return F10BeautifySaved{}, err
	}
	return F10BeautifySaved{
		Result:    F10BeautifyResult{View: view, SourceHash: rec.SourceHash, Model: rec.Model},
		CreatedAt: rec.CreatedAt,
		Saved:     true,
	}, nil
}

// keepF10Beautify keeps a plan, so that it is still there next time.
func (f *Facade) keepF10Beautify(code, block string, result F10BeautifyResult) error {
	if f.f10beauty == nil {
		return errors.New("本地存储未就绪")
	}
	plan, err := f10BeautifyPlanJSON(result.View)
	if err != nil {
		return err
	}
	return f.f10beauty.Save(f10beautify.Record{
		Code:       code,
		Block:      block,
		SourceHash: result.SourceHash,
		Plan:       plan,
		Model:      result.Model,
	})
}

// aiProvider is the model the beautification asks: the one the
// configuration names, the same provider the research workbench uses.
func (f *Facade) aiProvider() (llm.Provider, error) {
	if f.llmProvider != nil {
		return f.llmProvider, nil
	}
	agent := f.cfg.Agent
	if !agent.Enabled {
		return nil, errors.New("AI 未启用：请在「配置」里开启 Agent 后再美化")
	}
	if strings.TrimSpace(agent.Model) == "" {
		return nil, errors.New("AI 模型未配置：请在「配置」里填写模型名")
	}
	if strings.TrimSpace(agent.APIKeyEnv) == "" {
		return nil, errors.New("AI 密钥变量未配置：请在「配置」里填写 API Key 环境变量名")
	}
	if strings.TrimSpace(os.Getenv(agent.APIKeyEnv)) == "" {
		return nil, fmt.Errorf("环境变量 %s 未设置，AI 无法调用", agent.APIKeyEnv)
	}
	return openai.New(openai.Config{
		BaseURL:   agent.BaseURL,
		APIKeyEnv: agent.APIKeyEnv,
		Model:     agent.Model,
		Timeout:   f10BeautifyTimeout,
		MaxTokens: agent.MaxTokens,
	})
}
