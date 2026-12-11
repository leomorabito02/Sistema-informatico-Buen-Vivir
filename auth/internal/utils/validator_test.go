package utils_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"auth/internal/utils"
)

type DummyStruct struct {
	Name     string `validate:"required"`
	Password string `validate:"password"`
}

func TestGetValidator(t *testing.T) {
	v1 := utils.GetValidator()
	assert.NotNil(t, v1)
	
	// Should be a singleton
	v2 := utils.GetValidator()
	assert.Equal(t, v1, v2)
}

func TestValidator_PasswordCustom(t *testing.T) {
	v := utils.GetValidator()
	
	valid := &DummyStruct{Name: "Test", Password: "RightPassword123!"}
	err := v.Struct(valid)
	assert.NoError(t, err)

	invalid := &DummyStruct{Name: "Test", Password: "weak"}
	err = v.Struct(invalid)
	assert.Error(t, err)
}

func TestFormatValidationError(t *testing.T) {
	v := utils.GetValidator()

	invalid := &DummyStruct{Name: "", Password: "weak"}
	err := v.Struct(invalid)
	assert.Error(t, err)

	formatted := utils.FormatValidationError(err)
	assert.NotNil(t, formatted)
	assert.Equal(t, "required", formatted["Name"])
	assert.Equal(t, "password", formatted["Password"])

	// Test non-validation error
	genericErr := errors.New("generic error")
	formatted2 := utils.FormatValidationError(genericErr)
	assert.Nil(t, formatted2)
}

func TestValidator_MaxLimitsAndSanitization(t *testing.T) {
	// Arrange
	v := utils.GetValidator()
	tooLongPassword := strings.Repeat("Aa1!", 19) // 76 chars > 72

	type authSample struct {
		Password string `validate:"max=72,password"`
		Phone    string `validate:"phone"`
	}

	// Act
	pwErr := v.Struct(&authSample{Password: tooLongPassword, Phone: "+54 9 3547 45-6184"})
	phoneOk := v.Struct(&authSample{Password: "RightPass1!", Phone: "+54 9 3547 45-6184"})
	phoneBad := v.Struct(&authSample{Password: "RightPass1!", Phone: "<script>123456</script>"})
	sanitizedName := utils.SanitizeText("  Ana  <script>  Pérez\x00 ")
	sanitizedEmail := utils.SanitizeEmail("  ANA@Gmail.com \n")

	// Assert
	assert.Error(t, pwErr)
	assert.NoError(t, phoneOk)
	assert.Error(t, phoneBad)
	assert.Equal(t, "Ana script Pérez", sanitizedName)
	assert.Equal(t, "ana@gmail.com", sanitizedEmail)
}
