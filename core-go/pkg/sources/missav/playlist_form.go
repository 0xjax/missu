package missav

import (
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
)

// PlaylistForm 表示片单新建/更新的 Blade 表单字段集合（含 CSRF `_token`）。
type PlaylistForm struct {
	Action    string            `json:"action"`
	Fields    map[string]string `json:"fields"`
	NameField string            `json:"nameField"`
}

// PlaylistEditPage 表示「修改片单」页解析结果：当前值 + 更新表单 + 删除表单。
type PlaylistEditPage struct {
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	IsPublic     bool              `json:"isPublic"`
	Update       PlaylistForm      `json:"update"`
	DeleteAction string            `json:"deleteAction"`
	DeleteFields map[string]string `json:"deleteFields"`
}

// ToContract 转换为跨端冻结的 contract.PlaylistEditForm DTO。
func (p *PlaylistEditPage) ToContract() contract.PlaylistEditForm {
	if p == nil {
		return contract.PlaylistEditForm{}
	}
	return contract.PlaylistEditForm{
		Token:       p.Update.Fields["_token"],
		Name:        p.Name,
		Description: p.Description,
		Public:      p.IsPublic,
		DeleteURL:   p.DeleteAction,
		DeleteToken: p.DeleteFields["_token"],
	}
}

// ParseCreateForm 解析 `/playlists/create` 新建表单，取首个包含 `input[name]` 的表单。
// WARNING: 站点片单写操作无 JSON 接口，仅能消费服务端直出 Blade 表单并提交 `_token`。
func ParseCreateForm(rawHTML string) *PlaylistForm {
	doc, err := htmlx.ParseHTML(rawHTML, "")
	if err != nil {
		return nil
	}
	var formEl *goquery.Selection
	doc.Find("form").EachWithBreak(func(_ int, form *goquery.Selection) bool {
		if form.Find("input[name]").Length() > 0 {
			formEl = form
			return false
		}
		return true
	})
	if formEl == nil {
		return nil
	}
	return extractPlaylistForm(formEl)
}

// ParseEditForm 解析 `/playlists/{id}/edit` 修改页的当前值、更新表单与删除表单。
func ParseEditForm(rawHTML string) *PlaylistEditPage {
	doc, err := htmlx.ParseHTML(rawHTML, "")
	if err != nil {
		return nil
	}

	var updateEl *goquery.Selection
	doc.Find("form").EachWithBreak(func(_ int, form *goquery.Selection) bool {
		if form.Find("input[name]").Length() > 0 && form.Find("input[name='_method']").Length() == 0 {
			updateEl = form
			return false
		}
		return true
	})
	if updateEl == nil {
		return nil
	}
	update := extractPlaylistForm(updateEl)
	if update == nil {
		return nil
	}

	var deleteEl *goquery.Selection
	doc.Find("form").EachWithBreak(func(_ int, form *goquery.Selection) bool {
		methodVal, _ := form.Find("input[name='_method']").First().Attr("value")
		if strings.EqualFold(methodVal, "delete") {
			deleteEl = form
			return false
		}
		return true
	})

	name, _ := updateEl.Find("input[name]").First().Attr("value")
	description := updateEl.Find("textarea[name]").First().Text()
	isPublic := false
	updateEl.Find("input[type='radio'][name='is_public']").EachWithBreak(func(_ int, radio *goquery.Selection) bool {
		val, _ := radio.Attr("value")
		_, checked := radio.Attr("checked")
		if val == "1" && checked {
			isPublic = true
			return false
		}
		return true
	})

	deleteAction := ""
	deleteFields := map[string]string{}
	if deleteEl != nil {
		deleteAction, _ = deleteEl.Attr("action")
		deleteFields = collectFormFields(deleteEl)
	}

	return &PlaylistEditPage{
		Name:         name,
		Description:  description,
		IsPublic:     isPublic,
		Update:       *update,
		DeleteAction: deleteAction,
		DeleteFields: deleteFields,
	}
}

func extractPlaylistForm(form *goquery.Selection) *PlaylistForm {
	nameField := ""
	form.Find("input").EachWithBreak(func(_ int, input *goquery.Selection) bool {
		inputType, _ := input.Attr("type")
		if inputType == "" {
			inputType = "text"
		}
		name, _ := input.Attr("name")
		if (inputType == "text" || inputType == "search") && name != "" {
			nameField = name
			return false
		}
		return true
	})
	if nameField == "" {
		return nil
	}
	action, _ := form.Attr("action")
	return &PlaylistForm{
		Action:    action,
		Fields:    collectFormFields(form),
		NameField: nameField,
	}
}

func collectFormFields(form *goquery.Selection) map[string]string {
	fields := make(map[string]string)
	form.Find("input").Each(func(_ int, input *goquery.Selection) {
		name, _ := input.Attr("name")
		if name == "" {
			return
		}
		inputType, _ := input.Attr("type")
		if inputType == "" {
			inputType = "text"
		}
		switch inputType {
		case "submit", "button", "file":
			return
		case "checkbox", "radio":
			if _, checked := input.Attr("checked"); checked {
				val, _ := input.Attr("value")
				if val == "" {
					val = "on"
				}
				fields[name] = val
			}
		default:
			val, _ := input.Attr("value")
			fields[name] = val
		}
	})
	form.Find("textarea[name]").Each(func(_ int, textarea *goquery.Selection) {
		name, _ := textarea.Attr("name")
		if name != "" {
			fields[name] = textarea.Text()
		}
	})
	return fields
}
