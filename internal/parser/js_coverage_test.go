package parser

import (
	"strings"
	"testing"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

// Both fixtures are the exact files from cypress-cucumber@1e217686 that the
// blocked E2E question login-step-definition asks about.
const jsLoginPageFixture = `class homeSaucePage {
  elements = {
    usernameInput: () => cy.get("#user-name"),
    passwordInput: () => cy.get("#password"),
    loginBtn: () => cy.get("#login-button"),
    errorMessage: () => cy.get('h3[data-test="error"]'),
  };

  typeUsername(username) {
    this.elements.usernameInput().type(username);
  }

  typePassword(password) {
    this.elements.passwordInput().type(password);
  }

  clickLogin() {
    this.elements.loginBtn().click();
  }
}

module.exports = new homeSaucePage();
`

const jsStepDefinitionsFixture = `import {
  Given,
  When,
  And,
  Then,
} from "@badeball/cypress-cucumber-preprocessor";
const loginPage = require("../../pages/LoginPage");

Given("A user opens a saucelabs website", () => {
  cy.visit("/");
});
When("A user enters the username {string}", (username) => {
  loginPage.typeUsername(username);
});
When("A user provides incorrect credentials", (table) => {
  table.hashes().forEach((row) => {
    cy.log(row.username);
    cy.log(row.password);
    loginPage.typeUsername(row.username);
    loginPage.typePassword(row.password);
  });
});
And("A user enters the password {string}", (password) => {
  loginPage.typePassword(password);
});
And("A user clicks on the login button", () => {
  loginPage.clickLogin();
});
Then("the url will contains the inventory subdirectory", () => {
  cy.url().should("contains", "/inventory.html");
});
Then("The error message {string} is displayed", (errorMessage) => {
  loginPage.elements.errorMessage().should("have.text", errorMessage);
});
`

func parseJavaScriptFixture(t *testing.T, src string) (*gts.Tree, *gts.Language) {
	t.Helper()

	lang := grammars.JavascriptLanguage()
	tree, err := gts.NewParser(lang).Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse JavaScript fixture: %v", err)
	}
	return tree, lang
}

func TestExtractChunks_JavaScriptClassMethods(t *testing.T) {
	tree, lang := parseJavaScriptFixture(t, jsLoginPageFixture)

	got := map[string]bool{}
	for _, chunk := range ExtractChunks(tree, []byte(jsLoginPageFixture), lang) {
		if chunk.Type == ChunkFunction {
			got[chunk.Name] = true
		}
	}

	for _, method := range []string{"typeUsername", "typePassword", "clickLogin"} {
		if !got[method] {
			t.Errorf("class method %q was not extracted as a function chunk; chunks: %v", method, got)
		}
	}
}

func TestExtractReferences_JavaScriptMemberCall(t *testing.T) {
	tree, lang := parseJavaScriptFixture(t, jsStepDefinitionsFixture)

	refs := ExtractReferences(tree, []byte(jsStepDefinitionsFixture), lang, "cypress/e2e/step_definitions/login.js")
	for _, ref := range refs {
		if ref.Kind == RefCall && ref.Name == "loginPage.clickLogin" && ref.StartLine == 27 {
			return
		}
	}

	var calls []string
	for _, ref := range refs {
		if ref.Kind == RefCall {
			calls = append(calls, ref.Name)
		}
	}
	t.Errorf("no call reference to loginPage.clickLogin at line 27; call refs: %s", strings.Join(calls, ", "))
}
