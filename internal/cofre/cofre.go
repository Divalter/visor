// Package cofre guarda os gravadores cadastrados (endereços, usuários e
// senhas) num arquivo cifrado com uma senha mestra (ADR 0006).
//
// Formato do arquivo:
//
//	"DAVLIVRE-COFRE\x00\x01" (16 bytes: marca + versão)
//	iterações do PBKDF2 (u32, big-endian)
//	sal (16 bytes)
//	nonce do AES-GCM (12 bytes)
//	JSON cifrado com AES-256-GCM; o cabeçalho inteiro entra como dado
//	associado, então mexer em qualquer byte faz a abertura falhar.
package cofre

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	marca        = "DAVLIVRE-COFRE\x00\x01"
	tamCabecalho = len(marca) + 4 + 16 + 12
	// MinSenha é o tamanho mínimo da senha mestra.
	MinSenha = 10
)

// Iteracoes do PBKDF2-SHA256 para cofres novos (recomendação da OWASP).
// Os testes baixam esse valor para rodar depressa.
var Iteracoes = 600_000

var (
	// ErrSenhaErrada também cobre arquivo adulterado: o GCM não distingue.
	ErrSenhaErrada = errors.New("senha mestra errada (ou o arquivo do cofre foi alterado)")
	ErrSenhaCurta  = fmt.Errorf("a senha mestra precisa ter pelo menos %d caracteres", MinSenha)
	ErrJaExiste    = errors.New("já existe um cofre neste computador")
	ErrNaoExiste   = errors.New("ainda não há cofre neste computador")
	ErrNaoEhCofre  = errors.New("o arquivo não é um cofre do Visor")
	ErrNaoAchado   = errors.New("gravador não encontrado")
)

// Canal é uma câmera do gravador, com o nome lido do aparelho.
type Canal struct {
	Numero int    `json:"numero"` // começa em 1
	Nome   string `json:"nome"`
	// Só nos gravadores pelo ONVIF, lidos no cadastro: os perfis de mídia
	// e os caminhos RTSP (sem host) do stream principal e do extra.
	Perfil      string `json:"perfil,omitempty"`
	PerfilExtra string `json:"perfilExtra,omitempty"`
	RTSP        string `json:"rtsp,omitempty"`
	RTSPExtra   string `json:"rtspExtra,omitempty"`
	PTZ         bool   `json:"ptz,omitempty"`
	// Fonte de vídeo ONVIF da câmera: liga a câmera à gravação dela.
	Fonte string `json:"fonte,omitempty"`
}

// EstadoCanal é o estado de codificação de uma câmera (stream principal),
// lido do aparelho: resolução, codec e quadros por segundo.
type EstadoCanal struct {
	Numero    int    `json:"numero"` // começa em 1
	Resolucao string `json:"resolucao,omitempty"`
	Codec     string `json:"codec,omitempty"`
	FPS       int    `json:"fps,omitempty"`
	Audio     bool   `json:"audio,omitempty"`     // a câmera transmite áudio
	Movimento bool   `json:"movimento,omitempty"` // detecção de movimento ligada
}

// CameraRemota é uma câmera IP ligada a um NVR, lida do gravador. Nunca guarda
// a senha da câmera (quando o aparelho a devolve, ela é descartada).
type CameraRemota struct {
	Canal      int    `json:"canal"` // começa em 1
	Nome       string `json:"nome,omitempty"`
	IP         string `json:"ip,omitempty"`
	Modelo     string `json:"modelo,omitempty"`
	Serie      string `json:"serie,omitempty"`
	MAC        string `json:"mac,omitempty"`
	Protocolo  string `json:"protocolo,omitempty"`
	PoE        bool   `json:"poe,omitempty"`
	Habilitada bool   `json:"habilitada,omitempty"`
}

// DetalhesAparelho são os dados de identificação lidos do próprio gravador,
// guardados para aparecerem no cadastro mesmo com o aparelho fora do ar. São
// relidos (e regravados) a cada consulta.
type DetalhesAparelho struct {
	Fabricante   string         `json:"fabricante,omitempty"`
	Modelo       string         `json:"modelo,omitempty"`
	Hardware     string         `json:"hardware,omitempty"`
	Firmware     string         `json:"firmware,omitempty"`
	FirmwareData string         `json:"firmwareData,omitempty"`
	Serie        string         `json:"serie,omitempty"`
	MAC          string         `json:"mac,omitempty"`
	Canais       []EstadoCanal  `json:"canais,omitempty"`
	Cameras      []CameraRemota `json:"cameras,omitempty"` // câmeras IP de um NVR
	AtualizadoEm time.Time      `json:"atualizadoEm,omitempty"`
}

// Protocolos de cadastro (ADR 0011).
const (
	ProtocoloAPI   = ""      // API HTTP dos gravadores Intelbras
	ProtocoloONVIF = "onvif" // padrão aberto, para as demais marcas
)

// ServicosONVIF são os caminhos dos serviços, lidos no cadastro.
type ServicosONVIF struct {
	Media string `json:"media,omitempty"`
	PTZ   string `json:"ptz,omitempty"`
	// Media2: caminho do serviço de mídia novo; UsarMedia2: as câmeras
	// vieram dele.
	Media2     string `json:"media2,omitempty"`
	UsarMedia2 bool   `json:"usarMedia2,omitempty"`
	// Busca e Reproducao de gravações (Profile G); vazios = sem.
	Busca      string `json:"busca,omitempty"`
	Reproducao string `json:"reproducao,omitempty"`
	Gravacao   string `json:"gravacao,omitempty"`
}

// Gravador é um DVR/NVR cadastrado.
type Gravador struct {
	ID        string  `json:"id"`
	Nome      string  `json:"nome"`
	Endereco  string  `json:"endereco"` // IP ou nome na rede
	PortaHTTP int     `json:"portaHttp"`
	PortaRTSP int     `json:"portaRtsp"`
	Usuario   string  `json:"usuario"`
	Senha     string  `json:"senha"`
	Canais    []Canal `json:"canais"`
	Modelo    string  `json:"modelo,omitempty"`
	// SemCGI: o aparelho não libera a API HTTP para esse usuário; só o
	// vídeo por RTSP (ao vivo e reprodução) funciona.
	SemCGI bool `json:"semCgi,omitempty"`
	// Seguro: o aparelho atende a API (e o ONVIF) só por HTTPS, não por
	// HTTP puro (modo seguro de firmware novo). A PortaHTTP é então a do
	// TLS (costuma ser 443) e o vídeo vai por RTSP sobre TLS nessa mesma porta (PortaVideo). Cert próprio do aparelho é aceito sem conferir.
	Seguro   bool      `json:"seguro,omitempty"`
	CriadoEm time.Time `json:"criadoEm"`
	// Protocolo: ProtocoloAPI ou ProtocoloONVIF (a PortaHTTP é então a
	// do ONVIF).
	Protocolo string         `json:"protocolo,omitempty"`
	ONVIF     *ServicosONVIF `json:"onvif,omitempty"`
	// Detalhes: identificação lida do aparelho (modelo, firmware, série,
	// MAC, estado dos canais), atualizada a cada consulta.
	Detalhes *DetalhesAparelho `json:"detalhes,omitempty"`
}

// PortaVideo é a porta onde o vídeo é pedido. No modo seguro o aparelho
// atende o RTSP dentro do TLS na mesma porta da API (a 554 fica muda).
func (g Gravador) PortaVideo() int {
	porta, padrao := g.PortaRTSP, 554
	if g.Seguro {
		porta, padrao = g.PortaHTTP, 443
	}
	if porta == 0 {
		return padrao
	}
	return porta
}

// EhONVIF diz se o gravador foi cadastrado pelo ONVIF.
func (g Gravador) EhONVIF() bool { return g.Protocolo == ProtocoloONVIF }

// Dados é o conteúdo do cofre.
type Dados struct {
	Gravadores []Gravador `json:"gravadores"`
}

// Cofre aberto. A chave fica só na memória.
type Cofre struct {
	mu      sync.Mutex
	caminho string
	chave   []byte
	sal     []byte
	iter    int
	dados   Dados
}

// CaminhoPadrao devolve onde o cofre fica: $XDG_DATA_HOME/visor/cofre
// (~/.local/share/visor/cofre); no Windows, %LOCALAPPDATA%\visor\cofre.
func CaminhoPadrao() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if runtime.GOOS == "windows" {
		base = os.Getenv("LOCALAPPDATA")
	}
	if base == "" {
		casa, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(casa, ".local", "share")
	}
	return filepath.Join(base, "visor", "cofre"), nil
}

// Existe diz se há cofre (ou a cópia anterior dele) no caminho.
func Existe(caminho string) bool {
	if _, err := os.Stat(caminho); err == nil {
		return true
	}
	_, err := os.Stat(caminho + ".anterior")
	return err == nil
}

// Resetar apaga o cofre (e a cópia anterior). É o recurso para quando a
// senha-mestra foi perdida: o conteúdo cifrado fica inacessível de vez (vai
// ter que cadastrar/importar tudo de novo), mas o Visor não fica travado — um
// cofre novo é criado do zero no próximo uso. Não pede a senha de propósito:
// só se descarta o que ninguém consegue abrir sem ela; nada é revelado.
func Resetar(caminho string) error {
	for _, p := range []string{caminho, caminho + ".anterior"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func derivar(senha string, sal []byte, iter int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, senha, sal, iter, 32)
}

func aleatorio(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

// NovoID gera um identificador para um gravador.
func NovoID() string { return hex.EncodeToString(aleatorio(8)) }

// Criar cria um cofre vazio protegido pela senha.
func Criar(caminho, senha string) (*Cofre, error) {
	if len([]rune(senha)) < MinSenha {
		return nil, ErrSenhaCurta
	}
	if Existe(caminho) {
		return nil, ErrJaExiste
	}
	if err := os.MkdirAll(filepath.Dir(caminho), 0o700); err != nil {
		return nil, err
	}
	sal := aleatorio(16)
	chave, err := derivar(senha, sal, Iteracoes)
	if err != nil {
		return nil, err
	}
	c := &Cofre{caminho: caminho, chave: chave, sal: sal, iter: Iteracoes, dados: Dados{Gravadores: []Gravador{}}}
	if err := c.salvar(); err != nil {
		return nil, err
	}
	return c, nil
}

// Abrir decifra o cofre com a senha.
func Abrir(caminho, senha string) (*Cofre, error) {
	b, err := os.ReadFile(caminho)
	if errors.Is(err, os.ErrNotExist) {
		// Uma queda entre os dois renomes de salvar() deixa só a cópia anterior.
		b, err = os.ReadFile(caminho + ".anterior")
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNaoExiste
		}
	}
	if err != nil {
		return nil, err
	}
	if len(b) < tamCabecalho+16 || string(b[:len(marca)]) != marca {
		return nil, ErrNaoEhCofre
	}
	iter := int(binary.BigEndian.Uint32(b[len(marca):]))
	// Limite para um arquivo estranho não travar a abertura por minutos.
	if iter < 1 || iter > 50_000_000 {
		return nil, ErrNaoEhCofre
	}
	sal := append([]byte(nil), b[len(marca)+4:len(marca)+20]...)
	nonce := b[len(marca)+20 : tamCabecalho]
	chave, err := derivar(senha, sal, iter)
	if err != nil {
		return nil, err
	}
	gcm, err := novoGCM(chave)
	if err != nil {
		return nil, err
	}
	claro, err := gcm.Open(nil, nonce, b[tamCabecalho:], b[:tamCabecalho])
	if err != nil {
		return nil, ErrSenhaErrada
	}
	c := &Cofre{caminho: caminho, chave: chave, sal: sal, iter: iter}
	if err := json.Unmarshal(claro, &c.dados); err != nil {
		return nil, fmt.Errorf("conteúdo do cofre ilegível: %w", err)
	}
	if c.dados.Gravadores == nil {
		c.dados.Gravadores = []Gravador{}
	}
	return c, nil
}

func novoGCM(chave []byte) (cipher.AEAD, error) {
	bloco, err := aes.NewCipher(chave)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(bloco)
}

// salvar grava de forma atômica e guarda a versão anterior em .anterior.
func (c *Cofre) salvar() error {
	claro, err := json.Marshal(c.dados)
	if err != nil {
		return err
	}
	cab := make([]byte, 0, tamCabecalho)
	cab = append(cab, marca...)
	cab = binary.BigEndian.AppendUint32(cab, uint32(c.iter))
	cab = append(cab, c.sal...)
	cab = append(cab, aleatorio(12)...)
	gcm, err := novoGCM(c.chave)
	if err != nil {
		return err
	}
	saida := gcm.Seal(bytes.Clone(cab), cab[len(marca)+20:], claro, cab)

	tmp, err := os.CreateTemp(filepath.Dir(c.caminho), ".cofre-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(saida); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if _, err := os.Stat(c.caminho); err == nil {
		if err := os.Rename(c.caminho, c.caminho+".anterior"); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), c.caminho)
}

// Gravadores devolve uma cópia da lista.
func (c *Cofre) Gravadores() []Gravador {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Gravador, len(c.dados.Gravadores))
	for i, g := range c.dados.Gravadores {
		g.Canais = append([]Canal(nil), g.Canais...)
		if g.Detalhes != nil {
			d := *g.Detalhes
			d.Canais = append([]EstadoCanal(nil), g.Detalhes.Canais...)
			d.Cameras = append([]CameraRemota(nil), g.Detalhes.Cameras...)
			g.Detalhes = &d
		}
		out[i] = g
	}
	return out
}

// Gravador devolve um gravador pelo ID.
func (c *Cofre) Gravador(id string) (Gravador, error) {
	for _, g := range c.Gravadores() {
		if g.ID == id {
			return g, nil
		}
	}
	return Gravador{}, ErrNaoAchado
}

// Alterar aplica f nos dados e salva. Se f ou a gravação falharem, nada muda.
func (c *Cofre) Alterar(f func(d *Dados) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.chave == nil {
		return errors.New("o cofre está fechado")
	}
	antes, _ := json.Marshal(c.dados)
	if err := f(&c.dados); err != nil {
		json.Unmarshal(antes, &c.dados)
		return err
	}
	if err := c.salvar(); err != nil {
		json.Unmarshal(antes, &c.dados)
		return err
	}
	return nil
}

// TrocarSenha cifra o cofre de novo com outra senha (e sal novo).
func (c *Cofre) TrocarSenha(atual, nova string) error {
	if len([]rune(nova)) < MinSenha {
		return ErrSenhaCurta
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	conferir, err := derivar(atual, c.sal, c.iter)
	if err != nil {
		return err
	}
	if !bytes.Equal(conferir, c.chave) {
		return ErrSenhaErrada
	}
	sal := aleatorio(16)
	chave, err := derivar(nova, sal, Iteracoes)
	if err != nil {
		return err
	}
	velha, velhoSal, velhaIter := c.chave, c.sal, c.iter
	c.chave, c.sal, c.iter = chave, sal, Iteracoes
	if err := c.salvar(); err != nil {
		c.chave, c.sal, c.iter = velha, velhoSal, velhaIter
		return err
	}
	// A cópia anterior ainda abre com a senha antiga: some com ela.
	os.Remove(c.caminho + ".anterior")
	return nil
}

// Fechar apaga a chave e os dados da memória.
func (c *Cofre) Fechar() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.chave {
		c.chave[i] = 0
	}
	c.chave = nil
	c.dados = Dados{}
}

// Validar confere os campos de um gravador antes de salvar.
func Validar(g *Gravador) error {
	g.Nome = strings.TrimSpace(g.Nome)
	g.Endereco = strings.TrimSpace(g.Endereco)
	g.Usuario = strings.TrimSpace(g.Usuario)
	switch {
	case g.Nome == "":
		return errors.New("informe o nome do gravador")
	case g.Endereco == "" || strings.ContainsAny(g.Endereco, "/?#@ "):
		return errors.New("informe o endereço do gravador (IP ou nome, sem http://)")
	case g.Usuario == "":
		return errors.New("informe o usuário do gravador")
	case g.Protocolo != ProtocoloAPI && g.Protocolo != ProtocoloONVIF:
		return fmt.Errorf("protocolo desconhecido: %q", g.Protocolo)
	}
	if g.PortaHTTP == 0 {
		g.PortaHTTP = 80
	}
	if g.PortaRTSP == 0 {
		g.PortaRTSP = 554
	}
	if g.PortaHTTP < 1 || g.PortaHTTP > 65535 || g.PortaRTSP < 1 || g.PortaRTSP > 65535 {
		return errors.New("porta inválida (1 a 65535)")
	}
	return nil
}
