package core

import (
	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/llm"
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrCaptcha  = errors.New("请先人工输入图形验证码")
	ErrFinished = errors.New("本轮已结束")
)

type Entry struct {
	Num      int      `json:"num"`
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Score    int      `json:"score"`
	Correct  bool     `json:"correct"`
	Options  []string `json:"options,omitempty"`
	Choice   int      `json:"choice,omitempty"` // 1-based. Legacy entries have no options.
}

func (e *Engine) Start(ctx context.Context, code, token string, ids []int) error {
	cats, err := e.B.Categories(ctx)
	if err != nil {
		return err
	}
	var names []string
	for _, id := range ids {
		for _, c := range cats {
			if c.ID == id {
				names = append(names, c.Name)
				break
			}
		}
	}
	if len(names) != len(ids) {
		return errors.New("分类已变化，请刷新后重选")
	}
	if err = e.B.SubmitCaptcha(ctx, code, token, ids); err != nil {
		return err
	}
	e.History = nil
	e.Categories = names
	if err = e.saveHistory(); err != nil {
		return fmt.Errorf("验证已通过，历史记录重置失败：%w", err)
	}
	return e.save("categories", names)
}

func (e *Engine) Current(ctx context.Context) (bili.Question, error) {
	q, err := e.B.Question(ctx)
	var api *bili.APIError
	if errors.As(err, &api) && api.Code == 41051 {
		return q, ErrCaptcha
	}
	if err != nil {
		return q, err
	}
	if q.Num > 100 {
		return q, ErrFinished
	}
	return q, nil
}

func (e *Engine) Submit(ctx context.Context, q bili.Question, choice int) (Entry, error) {
	if q.Num < 1 || q.Num > 100 || choice < 0 || choice >= len(q.Answers) {
		return Entry{}, errors.New("题目或选项无效")
	}
	prior := 0
	if q.Num > 1 {
		if n := len(e.History); n > 0 && e.History[n-1].Num == q.Num-1 {
			prior = e.History[n-1].Score
		} else {
			r, err := e.B.Result(ctx)
			if err != nil {
				return Entry{}, err
			}
			prior = r.Score
		}
	}
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	// Once submission starts, finish reading the score even if Pause is pressed.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 40*time.Second)
	defer cancel()
	a := q.Answers[choice]
	if err := e.B.SubmitAnswer(finish, q.ID, a); err != nil {
		return Entry{}, fmt.Errorf("提交未确认，请重新取题：%w", err)
	}
	r, err := e.B.Result(finish)
	if err != nil {
		return Entry{}, fmt.Errorf("答案已提交，查分失败，请重新取题：%w", err)
	}
	item := Entry{Num: q.Num, Question: q.Text, Answer: a.Text, Score: r.Score, Correct: r.Score > prior, Options: optionTexts(q), Choice: choice + 1}
	if q.Num == 1 {
		e.History = nil
	}
	e.History = append(e.History, item)
	if err = e.saveHistory(); err != nil {
		return item, fmt.Errorf("答案已提交，本地记录保存失败：%w", err)
	}
	return item, nil
}

func (e *Engine) Auto(ctx context.Context, q bili.Question) (Entry, error) {
	return e.AutoProgress(ctx, q, nil, nil)
}

func optionTexts(q bili.Question) []string {
	options := make([]string, len(q.Answers))
	for i, a := range q.Answers {
		options[i] = a.Text
	}
	return options
}

func (e *Engine) AutoProgress(ctx context.Context, q bili.Question, progress, preview func(string)) (Entry, error) {
	if q.Num < 1 || q.Num > 100 {
		return Entry{}, ErrFinished
	}
	idx, err := llm.AnswerWithPreview(ctx, e.Config, q.Text, optionTexts(q), e.Categories, progress, preview)
	if err != nil {
		return Entry{}, err
	}
	if progress != nil {
		progress(fmt.Sprintf("已选择 %c，正在提交并核对得分", rune('A'+idx)))
	}
	return e.Submit(ctx, q, idx)
}
