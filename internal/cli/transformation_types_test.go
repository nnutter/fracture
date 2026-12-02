package cli

import (
	"fmt"
	"strings"
)

//sumtype:decl
type fixturePlacement interface {
	fixturePlacement()
}

type matrixFixture struct{}

func (matrixFixture) fixturePlacement() {}

type standaloneFixture struct{}

func (standaloneFixture) fixturePlacement() {}

type otherChangeFixture struct{}

func (otherChangeFixture) fixturePlacement() {}

type fixtureRole struct {
	placement fixturePlacement
}

func (r *fixtureRole) UnmarshalText(text []byte) error {
	switch string(text) {
	case "matrix":
		r.placement = matrixFixture{}
	case "standalone":
		r.placement = standaloneFixture{}
	case "other-change":
		r.placement = otherChangeFixture{}
	default:
		return fmt.Errorf("unknown fixture role %q", text)
	}
	return nil
}

func (r fixtureRole) preservesPaths() bool {
	_, standalone := r.placement.(standaloneFixture)
	return standalone
}

//sumtype:decl
type difficultyClass interface {
	difficultyClass()
}

type localSyntaxDifficulty struct{}

func (localSyntaxDifficulty) difficultyClass() {}

type dataFlowDifficulty struct{}

func (dataFlowDifficulty) difficultyClass() {}

type crossFileDifficulty struct{}

func (crossFileDifficulty) difficultyClass() {}

type semanticDifficulty struct{}

func (semanticDifficulty) difficultyClass() {}

type fixtureDifficulty struct {
	class  difficultyClass
	reason string
}

func (d fixtureDifficulty) String() string {
	var number int
	switch d.class.(type) {
	case nil:
		return ""
	case localSyntaxDifficulty:
		number = 1
	case dataFlowDifficulty:
		number = 2
	case crossFileDifficulty:
		number = 3
	case semanticDifficulty:
		number = 4
	}
	return fmt.Sprintf("%d (%s)", number, d.reason)
}

func (d *fixtureDifficulty) UnmarshalText(text []byte) error {
	number, reason, found := strings.Cut(string(text), " (")
	if !found {
		return fmt.Errorf("want difficulty in the form 'class (reason)', got %q", text)
	}
	reason, found = strings.CutSuffix(reason, ")")
	if !found {
		return fmt.Errorf("difficulty %q is missing its closing parenthesis", text)
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("difficulty %q is missing a reason", text)
	}

	var class difficultyClass
	switch number {
	case "1":
		class = localSyntaxDifficulty{}
	case "2":
		class = dataFlowDifficulty{}
	case "3":
		class = crossFileDifficulty{}
	case "4":
		class = semanticDifficulty{}
	default:
		return fmt.Errorf("unknown difficulty class %q", number)
	}
	*d = fixtureDifficulty{class: class, reason: reason}
	return nil
}
