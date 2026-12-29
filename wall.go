package main

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

const wallRepo = "therahulgoel/apps-factory"

func submitWall(id string, confirm, jsonOutput bool) error {
	if !regexp.MustCompile(`^[1-9][0-9]{0,18}$`).MatchString(id) {
		return errors.New("replace APP_ID with your numeric App Store ID")
	}
	appURL := "https://apps.apple.com/app/id" + id
	result := map[string]any{"schema_version": "1.0", "success": true, "app_url": appURL, "submitted": false}
	message := "Preview only. Add --confirm to publicly submit " + appURL + " to " + wallRepo + " using your GitHub account. Only submit apps you maintain or have permission to share."
	if confirm {
		if _, err := exec.LookPath("gh"); err != nil {
			return errors.New("install GitHub CLI and run gh auth login before submitting")
		}
		body := "Please review " + appURL + " for the Wall of Apps. I confirm that this app uses Apps Factory and I have permission to feature it."
		out, err := output("", "gh", "api", "--hostname", "github.com", "--method", "POST", "repos/"+wallRepo+"/issues", "-f", "title=[Showcase] App "+id, "-f", "body="+body, "--jq", ".html_url")
		if err != nil || !strings.HasPrefix(strings.TrimSpace(string(out)), "https://github.com/"+wallRepo+"/issues/") {
			return errors.New("could not confirm submission. Check GitHub issues before retrying and verify gh auth status")
		}
		link := strings.TrimSpace(string(out))
		result["submitted"] = true
		result["issue_url"] = link
		message = "Submitted for review at " + link
	}
	result["message"] = message
	if jsonOutput {
		emit(result)
	} else {
		fmt.Println(message)
	}
	return nil
}
