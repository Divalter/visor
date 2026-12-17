import { render, screen, waitFor, fireEvent, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App'
import type { Arquivo, EstadoTela } from './api'
import { Leitor } from './aovivo'
import { duracao, horaGravador, tamanho, tipoMime } from './formato'

const convertido: Arquivo = {
  id: 'a1',
  nome: 'camera.dav',
  tamanho: 1536,
  estado: 'convertido',
  progresso: 0,
  info: {
    tamanho: 1536,
    registros: 10,
    descartados: 0,
    canais: [
      {
        canal: 1,
        video: 'H.265',
        largura: 1920,
        altura: 1080,
        qps: 25,
        quadros: 100,
        quadrosChave: 4,
        inicio: '2026-11-30T23:59:50Z',
        fim: '2026-12-01T00:00:03Z',
        duracaoMs: 13000,
        audio: 'G.711 μ-law',
        taxaAudio: 8000,
        buracos: [{ de: '2026-11-30T23:59:52Z', ate: '2026-12-01T00:00:01Z' }],
      },
    ],
  },
  resultado: {
    saidas: [
      { nome: 'camera-c1.mp4', tipo: 'video', canal: 1, parte: 1, codec: 'hvc1', largura: 1920, altura: 1080, duracaoMs: 13000, tamanho: 2048 },
    ],
    descartados: 0,
    avisos: ['canal 1: aviso de teste'],
  },
}

describe('formato', () => {
  it('formata tamanho, duração e hora do gravador', () => {
    expect(tamanho(1536)).toBe('1,5 KB')
    expect(duracao(3723000)).toBe('1h02min03s')
    expect(duracao(13000)).toBe('13s')
    expect(horaGravador('2026-11-30T23:59:50Z')).toBe('30/11/2026 23:59:50')
    expect(horaGravador('0001-01-01T00:00:00Z')).toBe('—')
    expect(tipoMime('hvc1')).toContain('hvc1.1.6.L93.B0')
  })
})

describe('Leitor do fluxo de vídeo', () => {
  it('separa mensagens que chegam em pedaços', () => {
    const msg = (quadro: number, tipo: number, dados: number[]) => {
      const b = new Uint8Array(9 + dados.length)
      const v = new DataView(b.buffer)
      v.setUint32(0, quadro)
      b[4] = tipo
      v.setUint32(5, dados.length)
      b.set(dados, 9)
      return b
    }
    const tudo = new Uint8Array([...msg(3, 0x45, [1, 2, 3]), ...msg(4, 0x46, []), ...msg(3, 0x49, [9])])
    const vistos: string[] = []
    const l = new Leitor((q, t, d) => vistos.push(`${q}${String.fromCharCode(t)}${d.join(',')}`))
    l.receber(tudo.slice(0, 5))
    l.receber(tudo.slice(5, 11))
    expect(vistos).toEqual([])
    l.receber(tudo.slice(11))
    expect(vistos).toEqual(['3E1,2,3', '4F', '3I9'])
  })
})

let chamadas: { url: string; init?: RequestInit }[]

function simular(estado: Partial<EstadoTela>, respostas: Record<string, unknown> = {}) {
  chamadas = []
  vi.stubGlobal('EventSource', undefined)
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      chamadas.push({ url, init })
      if (url === '/api/estado') return new Response(JSON.stringify(estado))
      if (url in respostas) return new Response(JSON.stringify(respostas[url]))
      return new Response(null, { status: 204 })
    }),
  )
}

describe('Gravadores', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('cria o cofre conferindo a repetição da senha', async () => {
    simular({ arquivos: [], cofre: { existe: false, aberto: false } })
    render(<App />)
    expect(await screen.findByRole('heading', { name: 'Criar o cofre' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Senha mestra'), { target: { value: 'senha-mestra-1' } })
    fireEvent.change(screen.getByLabelText('Repita a senha'), { target: { value: 'outra-coisa-1' } })
    fireEvent.click(screen.getByRole('button', { name: 'Criar o cofre' }))
    expect(await screen.findByText('As duas senhas não são iguais.')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Repita a senha'), { target: { value: 'senha-mestra-1' } })
    fireEvent.click(screen.getByRole('button', { name: 'Criar o cofre' }))
    await waitFor(() => expect(chamadas.some((c) => c.url === '/api/cofre/criar')).toBe(true))
    const init = chamadas.find((c) => c.url === '/api/cofre/criar')?.init ?? {}
    expect(init.body).toBe(JSON.stringify({ senha: 'senha-mestra-1' }))
  })

  it('lista os gravadores e abre o mosaico', async () => {
    simular({
      arquivos: [],
      cofre: { existe: true, aberto: true },
      gravadores: [
        {
          id: 'g1',
          nome: 'Loja 1',
          endereco: '10.0.0.5',
          portaHttp: 80,
          portaRtsp: 554,
          usuario: 'admin',
          modelo: 'NVR-TESTE',
          canais: [
            { numero: 1, nome: 'Portão' },
            { numero: 2, nome: 'Fundos' },
          ],
        },
      ],
      gravacoes: [],
    })
    render(<App />)
    const cartao = await screen.findByRole('article', { name: 'Loja 1' })
    expect(cartao).toHaveTextContent('10.0.0.5:80')
    expect(cartao).toHaveTextContent('2 câmeras · NVR-TESTE')
    // Um clique mostra os detalhes ao lado.
    fireEvent.click(cartao)
    expect(screen.getByRole('complementary', { name: 'Detalhes do gravador' })).toHaveTextContent('HTTP 80 · RTSP 554')
    fireEvent.click(screen.getByRole('button', { name: 'Abrir' }))
    expect(await screen.findByText('1. Portão')).toBeInTheDocument()
    expect(screen.getByText('2. Fundos')).toBeInTheDocument()
    // jsdom não tem MSE: a câmera avisa em vez de quebrar.
    expect(screen.getAllByText(/não consegue tocar o vídeo ao vivo/)).toHaveLength(2)
    fireEvent.click(screen.getByRole('tab', { name: 'Gravações no aparelho' }))
    expect(await screen.findByRole('button', { name: 'Buscar' })).toBeInTheDocument()
  })

  it('busca na rede e cadastra com o endereço preenchido', async () => {
    const g1 = { id: 'g1', nome: 'Loja 1', endereco: '10.0.0.5', portaHttp: 80, portaRtsp: 554, usuario: 'admin', canais: [] }
    simular(
      { arquivos: [], cofre: { existe: true, aberto: true }, gravadores: [g1], gravacoes: [] },
      {
        '/api/rede/buscar': {
          aparelhos: [
            { ip: '10.0.0.5', modelo: 'NVR-A', cadastrado: 'g1' },
            { ip: '10.0.0.9', nome: 'Depósito', modelo: 'NVR-B' },
          ],
        },
      },
    )
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Buscar na rede' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Só a rede local (ONVIF)' }))
    // O já cadastrado não aparece de novo; o outro vira cartão "Novo".
    const novo = await screen.findByRole('article', { name: 'Depósito' })
    expect(novo).toHaveTextContent('Novo')
    expect(screen.getAllByRole('article')).toHaveLength(2)
    expect(screen.getByRole('button', { name: 'Novos na rede (1)' })).toBeInTheDocument()
    const init = chamadas.find((c) => c.url === '/api/rede/buscar')?.init ?? {}
    expect(init.method).toBe('POST')
    fireEvent.click(screen.getByRole('button', { name: 'Cadastrar' }))
    expect(await screen.findByRole('dialog', { name: 'Cadastrar gravador' })).toBeInTheDocument()
    expect(screen.getByLabelText('Endereço (IP ou nome)')).toHaveValue('10.0.0.9')
    expect(screen.getByLabelText('Nome')).toHaveValue('Depósito')
  })
})

describe('Painel novo', () => {
  afterEach(() => vi.unstubAllGlobals())
  const g1 = { id: 'g1', nome: 'Loja 1', endereco: '10.0.0.5', portaHttp: 80, portaRtsp: 554, usuario: 'admin', canais: [{ numero: 1, nome: 'Portão' }, { numero: 2, nome: 'Fundos' }] }
  const g2 = { id: 'g2', nome: 'Depósito', endereco: '10.0.1.5', portaHttp: 80, portaRtsp: 554, usuario: 'admin', canais: [{ numero: 1, nome: 'Doca' }] }
  const base = { arquivos: [], cofre: { existe: true, aberto: true }, gravadores: [g1, g2], gravacoes: [] }

  it('mostra quem está no ar, filtra e procura', async () => {
    simular(base, { '/api/gravadores/situacao': { situacao: { g1: { online: true, ms: 3 }, g2: { online: false } } } })
    render(<App />)
    expect(await screen.findByRole('button', { name: 'No ar (1)' })).toBeInTheDocument()
    expect(screen.getByRole('article', { name: 'Loja 1' })).toHaveTextContent('No ar')
    expect(screen.getByRole('article', { name: 'Depósito' })).toHaveTextContent('Fora do ar')
    fireEvent.click(screen.getByRole('button', { name: 'Fora do ar (1)' }))
    expect(screen.queryByRole('article', { name: 'Loja 1' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Todos (2)' }))
    fireEvent.change(screen.getByLabelText('Procurar gravador'), { target: { value: '10.0.0' } })
    expect(screen.getByRole('article', { name: 'Loja 1' })).toBeInTheDocument()
    expect(screen.queryByRole('article', { name: 'Depósito' })).toBeNull()
  })

  it('testa a conexão sem login no cadastro', async () => {
    simular(base, {
      '/api/rede/testar': { parece: true, ms: 40, achado: { ip: '10.0.0.9', portas: [80, 554], realm: 'Login to XYZ' } },
    })
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Cadastrar por IP' }))
    fireEvent.change(screen.getByLabelText('Endereço (IP ou nome)'), { target: { value: '10.0.0.9' } })
    fireEvent.click(screen.getByRole('button', { name: 'Testar conexão' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Respondeu nas portas 80, 554 · identifica-se como “Login to XYZ”')
    const init = chamadas.find((c) => c.url === '/api/rede/testar')?.init ?? {}
    expect(JSON.parse(String(init.body))).toEqual({ endereco: '10.0.0.9', portaHttp: 80, portaRtsp: 554 })
  })

  it('monta o mosaico com câmeras de dois gravadores e salva a foto', async () => {
    localStorage.clear()
    simular(base, { '/api/fotos': { pasta: '/home/x/Vídeos/visor/fotos/agora', salvas: ['a.jpg', 'b.jpg'], erros: null } })
    render(<App />)
    fireEvent.click(await screen.findByRole('tab', { name: 'Ao vivo' }))
    expect(screen.getByText(/Escolha câmeras na lista/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Todas as câmeras de Loja 1' }))
    // Os gravadores vêm recolhidos: expande o Depósito para escolher a câmera.
    expect(screen.queryByRole('button', { name: '01 · Doca' })).toBeNull()
    const expandir = screen.getByRole('button', { name: /^Depósito/ })
    expect(expandir).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(expandir)
    expect(expandir).toHaveAttribute('aria-expanded', 'true')
    fireEvent.click(screen.getByRole('button', { name: '01 · Doca' }))
    expect(screen.getByRole('button', { name: 'Abrir Doca (Depósito)' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: /^Abrir / })).toHaveLength(3)
    fireEvent.click(screen.getByRole('button', { name: 'Destaque 1+5' }))
    expect(JSON.parse(localStorage.getItem('visor.mosaico') ?? '{}').layout).toBe('destaque')
    fireEvent.click(screen.getByRole('button', { name: 'Foto do mosaico' }))
    expect(await screen.findByText(/2 fotos salvas em/)).toBeInTheDocument()
    const init = chamadas.find((c) => c.url === '/api/fotos')?.init ?? {}
    expect(JSON.parse(String(init.body)).cameras).toHaveLength(3)
    // Tirar uma câmera.
    fireEvent.click(screen.getByRole('button', { name: '01 · Doca' }))
    expect(screen.getAllByRole('button', { name: /^Abrir / })).toHaveLength(2)
  })
})

describe('Tema', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('troca entre claro e escuro e lembra a escolha', async () => {
    localStorage.setItem('visor.tema', 'claro')
    simular({ arquivos: [], cofre: { existe: true, aberto: true }, gravadores: [], gravacoes: [] })
    render(<App />)
    const sw = await screen.findByRole('switch', { name: 'Tema escuro' })
    expect(sw).toHaveAttribute('aria-checked', 'false')
    await waitFor(() => expect(document.documentElement.dataset.tema).toBe('claro'))
    fireEvent.click(sw)
    expect(sw).toHaveAttribute('aria-checked', 'true')
    await waitFor(() => expect(document.documentElement.dataset.tema).toBe('escuro'))
    expect(localStorage.getItem('visor.tema')).toBe('escuro')
  })
})

describe('Varredura de redes', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('sugere a rede local, varre a rede digitada e lembra dela', async () => {
    localStorage.clear()
    simular(
      { arquivos: [], cofre: { existe: true, aberto: true }, gravadores: [], gravacoes: [] },
      {
        '/api/rede/locais': { redes: ['10.0.5.0/24'] },
        '/api/rede/varredura': { rodando: false, redes: '', total: 0, feitos: 0, achados: [], parada: false, duracaoMs: 0 },
        '/api/rede/varrer': {
          rodando: false,
          redes: '10.*.0.2',
          total: 256,
          feitos: 256,
          parada: false,
          duracaoMs: 4000,
          achados: [{ ip: '192.168.1.10', realm: 'Login to ABC123', portas: [80, 554, 37777] }],
        },
      },
    )
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Buscar na rede' }))
    const campo = await screen.findByLabelText('Redes para varrer')
    await waitFor(() => expect(campo).toHaveValue('10.0.5.0/24'))
    fireEvent.change(campo, { target: { value: '10.*.0.2' } })
    fireEvent.click(screen.getByRole('button', { name: 'Varrer' }))
    const novo = await screen.findByRole('article', { name: 'Login to ABC123' })
    expect(novo).toHaveTextContent('Portas 80, 554, 37777')
    expect(novo).toHaveTextContent('192.168.1.10')
    expect(screen.getByText(/256 de 256 endereços/)).toBeInTheDocument()
    const init = chamadas.find((c) => c.url === '/api/rede/varrer')?.init ?? {}
    expect(init.body).toBe(JSON.stringify({ redes: '10.*.0.2' }))
    expect(localStorage.getItem('visor.redes')).toBe('10.*.0.2')
    // Clicar no cartão mostra o que se sabe dele, sem login.
    fireEvent.click(novo)
    expect(screen.getByRole('complementary', { name: 'Detalhes do gravador' })).toHaveTextContent('Login to ABC123')
    fireEvent.click(screen.getByRole('button', { name: 'Cadastrar este gravador' }))
    expect(screen.getByRole('dialog', { name: 'Cadastrar gravador' })).toBeInTheDocument()
    expect(screen.getByLabelText('Endereço (IP ou nome)')).toHaveValue('192.168.1.10')
    // Esc fecha o modal.
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})

describe('Cadastro sem CGI', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('pede a quantidade de câmeras quando o gravador não libera a API', async () => {
    const corpos: string[] = []
    vi.stubGlobal('EventSource', undefined)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/estado')
          return new Response(JSON.stringify({ arquivos: [], cofre: { existe: true, aberto: true }, gravadores: [], gravacoes: [] }))
        if (url === '/api/gravadores') {
          corpos.push(String(init?.body))
          if (corpos.length === 1) return new Response(JSON.stringify({ semCgi: true, error: 'não libera a API (CGI)' }), { status: 502 })
          return new Response(JSON.stringify({ gravador: {}, info: { deslocamento: 0, soBasic: false, avisos: ['só vídeo'] } }))
        }
        return new Response(null, { status: 204 })
      }),
    )
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Cadastrar por IP' }))
    fireEvent.change(screen.getByLabelText('Nome'), { target: { value: 'Loja Centro' } })
    fireEvent.change(screen.getByLabelText('Endereço (IP ou nome)'), { target: { value: '10.0.0.9' } })
    fireEvent.change(screen.getByLabelText('Senha'), { target: { value: 'x' } })
    fireEvent.click(screen.getByRole('button', { name: 'Salvar' }))
    expect(await screen.findByText('não libera a API (CGI)')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Quantas câmeras o gravador tem'), { target: { value: '8' } })
    fireEvent.click(screen.getByRole('button', { name: 'Salvar' }))
    expect(await screen.findByText('só vídeo')).toBeInTheDocument()
    expect(JSON.parse(corpos[0]).qtdCanais).toBeUndefined()
    expect(JSON.parse(corpos[1]).qtdCanais).toBe(8)
  })
})

describe('Cadastro pelo ONVIF', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('manda o protocolo, troca o nome da porta e esconde a configuração', async () => {
    const corpos: string[] = []
    const onvif = { id: 'h1', nome: 'Outra marca', endereco: '10.0.0.7', portaHttp: 80, portaRtsp: 554, usuario: 'onvif', protocolo: 'onvif',
      canais: [{ numero: 1, nome: 'Câmera 1' }] }
    vi.stubGlobal('EventSource', undefined)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/estado')
          return new Response(JSON.stringify({ arquivos: [], cofre: { existe: true, aberto: true }, gravadores: [onvif], gravacoes: [] }))
        if (url === '/api/gravadores') {
          corpos.push(String(init?.body))
          return new Response(JSON.stringify({ gravador: onvif, info: { deslocamento: 0, soBasic: false, avisos: ['pelo ONVIF'] } }))
        }
        if (url === '/api/gravadores/situacao') return new Response(JSON.stringify({}))
        return new Response(null, { status: 204 })
      }),
    )
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Cadastrar por IP' }))
    expect(screen.getByLabelText('Porta HTTP')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Outras marcas (ONVIF)' }))
    expect(screen.getByLabelText('Porta ONVIF (HTTP)')).toBeInTheDocument()
    expect(screen.getByText(/ONVIF vem desligado de fábrica/)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Nome'), { target: { value: 'Outra marca' } })
    fireEvent.change(screen.getByLabelText('Endereço (IP ou nome)'), { target: { value: '10.0.0.7' } })
    fireEvent.change(screen.getByLabelText('Senha'), { target: { value: 'x' } })
    fireEvent.click(screen.getByRole('button', { name: 'Salvar' }))
    expect(await screen.findByText('pelo ONVIF')).toBeInTheDocument()
    expect(JSON.parse(corpos[0]).protocolo).toBe('onvif')
    fireEvent.keyDown(document, { key: 'Escape' })

    // No inspetor, Gravações sim (busca pelo ONVIF), Configurar não.
    fireEvent.click(await screen.findByText(/· ONVIF/))
    const insp = screen.getByRole('complementary', { name: 'Detalhes do gravador' })
    expect(within(insp).getByRole('button', { name: /Ao vivo/ })).toBeInTheDocument()
    expect(within(insp).getByRole('button', { name: /Gravações/ })).toBeInTheDocument()
    expect(within(insp).queryByRole('button', { name: /Configurar/ })).toBeNull()
  })
})

describe('App', () => {
  beforeEach(() => simular({ arquivos: [convertido] }))
  afterEach(() => vi.unstubAllGlobals())

  it('mostra o arquivo, os dados e o aviso de H.265', async () => {
    render(<App />)
    fireEvent.click(await screen.findByRole('tab', { name: /Arquivos .dav/ }))
    expect(await screen.findByText('camera.dav')).toBeInTheDocument()
    expect(screen.getByText('H.265 1920×1080, 25 quadros/s')).toBeInTheDocument()
    expect(screen.getByText('30/11/2026 23:59:50')).toBeInTheDocument()
    expect(screen.getByText('1 trecho (9s)')).toBeInTheDocument()
    expect(screen.getByText('canal 1: aviso de teste')).toBeInTheDocument()
    // jsdom não toca vídeo nenhum: aparece a orientação de baixar.
    expect(screen.getByText(/não toca H.265/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Baixar' })).toHaveAttribute('href', '/api/arquivos/a1/saidas/0?baixar=1')
  })

  it('converte de novo com o áudio em .wav e o cabeçalho da tela', async () => {
    render(<App />)
    fireEvent.click(await screen.findByRole('tab', { name: /Arquivos .dav/ }))
    fireEvent.click(await screen.findByRole('button', { name: 'Converter de novo' }))
    await waitFor(() => expect(chamadas.some((c) => c.url === '/api/arquivos/a1/converter')).toBe(true))
    const init = chamadas.find((x) => x.url === '/api/arquivos/a1/converter')?.init ?? {}
    const cabecalhos = (init.headers ?? {}) as Record<string, string>
    expect(init.method).toBe('POST')
    expect(cabecalhos['X-Visor']).toBe('1')
    expect(init.body).toBe(JSON.stringify({ audio: true }))
  })

  it('fecha o Visor', async () => {
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Fechar o Visor' }))
    expect(await screen.findByText(/foi fechado/)).toBeInTheDocument()
  })
})
