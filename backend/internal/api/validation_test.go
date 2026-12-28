package api

import (
	"fmt"
	"testing"

	"github.com/danielgtaylor/huma/v2/validation"
)

func TestValidationMessagesLeaveTechnicalDetailsOut(t *testing.T) {
	for got, want := range map[string]string{
		fmt.Sprintf(validation.MsgExpectedRFC5322Email, "mail: missing '@'"): "Địa chỉ email không hợp lệ.",
		fmt.Sprintf(validation.MsgExpectedMatchPattern, `\S`):                "Nội dung bị trống hoặc không đúng định dạng.",
		fmt.Sprintf(validation.MsgExpectedBePattern, "some text"):            "Nội dung không được để trống.",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
