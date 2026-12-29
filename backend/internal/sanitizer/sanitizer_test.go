package sanitizer

import "testing"

func TestText_StripsHTMLControlCharsAndExtraSpaces(t *testing.T) {
	// Arrange
	input := "  <script>alert(1)</script>  Juan\x00\t  Pérez \n "

	// Act
	got := Text(input)

	// Assert
	want := "alert(1) Juan Pérez"
	if got != want {
		t.Errorf("Text() = %q, want %q", got, want)
	}
}

func TestEnum_NormalizesLowercase(t *testing.T) {
	// Arrange
	input := "  \tEFECTIVO\r\n "

	// Act
	got := Enum(input)

	// Assert
	if got != "efectivo" {
		t.Errorf("Enum() = %q, want efectivo", got)
	}
}

func TestUsername_PreservesCaseAndStripsControlChars(t *testing.T) {
	// Arrange
	input := " AdminUser\x00 "

	// Act
	got := Username(input)

	// Assert
	if got != "AdminUser" {
		t.Errorf("Username() = %q, want AdminUser", got)
	}
}
