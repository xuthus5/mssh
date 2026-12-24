package model

import "time"

const DefaultMacroGroupName = "默认分组"

type MacroGroup struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	IsDefault bool      `json:"is_default"`
	SortOrder int       `json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Macro struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Command   string    `json:"command"`
	FilePath  string    `json:"file_path"`
	Shortcut  string    `json:"shortcut"`
	DelayMs   int       `json:"delay_ms"`
	GroupID   int64     `json:"group_id"`
	SortOrder int       `json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
}
