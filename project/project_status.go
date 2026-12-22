package project

// StatusArchived is the status of a project that has been archived.
const StatusArchived = "archived"

// StatusOptions are the statuses offered by the TUI and GUI.
var StatusOptions = []string{
	"in progress",
	"to do",
	"in review",
	"completed",
	"inactive",
	StatusArchived,
	"parked",
}
