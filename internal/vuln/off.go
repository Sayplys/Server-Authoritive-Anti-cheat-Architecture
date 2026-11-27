//go:build !vulnerable

package vuln

import "errors"

// Enabled é false no binário oficial.
const Enabled = false

// Off devolve sempre false no binário oficial.
func Off(Defense) bool { return false }

// Disable não existe no binário oficial.
func Disable(string) error { return errors.New("binário oficial: nenhuma defesa pode ser desativada") }

// Disabled devolve nil no binário oficial.
func Disabled() []string { return nil }

// Banner é vazio no binário oficial.
func Banner() string { return "" }
