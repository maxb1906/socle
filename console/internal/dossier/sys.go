package dossier

import (
	"os/user"

	"github.com/maxb1906/socle/v2/suite"
)

func osName() string { return suite.CurrentHost().OS }

func currentUser() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	return u.Username
}
