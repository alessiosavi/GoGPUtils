package redact_test

import (
	"fmt"

	"github.com/alessiosavi/GoGPUtils/redact"
)

func ExampleSecret() {
	config := struct {
		User     string
		Password redact.Secret
	}{
		User:     "app",
		Password: redact.NewSecret("fixture"),
	}
	fmt.Printf("%+v\n", config)
	fmt.Println(redact.URL("https://app:fixture@example.test/api?limit=5"))
	fmt.Println(redact.DSN("host=db.example dbname=app password='fixture'"))
	// Output:
	// {User:app Password:REDACTED}
	// https://app:REDACTED@example.test/api?limit=5
	// host=db.example dbname=app password=REDACTED
}

func ExampleExact() {
	redactLine := redact.Exact("fixture+token")
	fmt.Println(redactLine("request=fixture+token retry=fixture%2Btoken status=ok"))
	// Output:
	// request=REDACTED retry=REDACTED status=ok
}
