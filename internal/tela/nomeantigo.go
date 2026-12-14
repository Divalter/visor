package tela

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// O programa se chamava davlivre (ADR 0010). Na primeira vez com o nome
// novo, as pastas padrão antigas (cofre e gravações) mudam de nome para
// as novas, se as novas ainda não existirem. Nada é apagado.

const nomeAntigo = "davlivre"

// migrarPasta renomeia a pasta irmã chamada nomeAntigo para nova. Devolve
// true se mudou alguma coisa.
func migrarPasta(nova string) (bool, error) {
	antiga := filepath.Join(filepath.Dir(nova), nomeAntigo)
	if _, err := os.Stat(nova); !errors.Is(err, fs.ErrNotExist) {
		return false, nil // a nova já existe (ou não dá para saber): não mexe
	}
	st, err := os.Stat(antiga)
	if err != nil || !st.IsDir() {
		return false, nil
	}
	if err := os.Rename(antiga, nova); err != nil {
		return false, err
	}
	return true, nil
}
