// Informações do gravador: o endereço do cadastro mais a identificação lida
// do próprio aparelho (fabricante, modelo, hardware, firmware, série, MAC) e o
// estado de codificação de cada câmera. Os dados são guardados no cofre e
// relidos a cada abertura; se o aparelho não responder, mostram-se os
// guardados.
import { useEffect, useState } from 'react'
import * as api from './api'
import type { Gravador, DetalhesAparelho } from './api'
import { Tecnologias } from './Tecnologias'

function quando(iso?: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime())) return ''
  return d.toLocaleString('pt-BR')
}

function Linha({ rotulo, valor }: { rotulo: string; valor?: string }) {
  if (!valor) return null
  return (
    <div className="info-linha">
      <dt>{rotulo}</dt>
      <dd>{valor}</dd>
    </div>
  )
}

export default function Informacoes({ gravador: g }: { gravador: Gravador }) {
  const onvif = api.ehONVIF(g)
  const [det, setDet] = useState<DetalhesAparelho | undefined>(g.detalhes)
  const [carregando, setCarregando] = useState(true)
  const [erro, setErro] = useState('')
  const [aviso, setAviso] = useState('')
  const [recarga, setRecarga] = useState(0)

  useEffect(() => {
    let vivo = true
    setCarregando(true)
    setErro('')
    setAviso('')
    api
      .detalhesGravador(g.id)
      .then((r) => {
        if (!vivo) return
        setDet(r.detalhes)
        if (!r.atualizado && r.aviso) setAviso(r.aviso)
      })
      .catch((e: unknown) => vivo && setErro(e instanceof Error ? e.message : 'falha ao ler o aparelho'))
      .finally(() => vivo && setCarregando(false))
    return () => {
      vivo = false
    }
  }, [g.id, recarga])

  const nomeCanal = (numero: number) => g.canais.find((c) => c.numero === numero)?.nome
  const firmware = det?.firmware && det.firmwareData ? `${det.firmware} (${det.firmwareData})` : det?.firmware

  return (
    <section className="cartao info-aparelho" aria-label={`Informações de ${g.nome}`}>
      <div className="barra-acoes">
        <h2>Informações</h2>
        <button type="button" className="secundario" disabled={carregando} onClick={() => setRecarga((x) => x + 1)}>
          {carregando ? 'Lendo…' : 'Atualizar'}
        </button>
      </div>

      {aviso && (
        <p className="aviso" role="status">
          {aviso}
        </p>
      )}
      {erro && <p className="erro">{erro}</p>}

      <dl className="info-grade">
        <Linha rotulo="Endereço (IP)" valor={`${g.endereco}:${g.portaHttp}`} />
        <Linha rotulo="Protocolo" valor={onvif ? 'ONVIF (outras marcas)' : g.semCgi ? 'Só vídeo (RTSP)' : 'API HTTP (Intelbras)'} />
        <Linha rotulo="Modo seguro" valor={g.seguro ? 'Sim (API e vídeo por HTTPS/TLS)' : undefined} />
        <Linha rotulo="Fabricante" valor={det?.fabricante} />
        <Linha rotulo="Modelo" valor={det?.modelo || g.modelo} />
        <Linha rotulo="Versão de hardware" valor={det?.hardware} />
        <Linha rotulo="Firmware" valor={firmware} />
        <Linha rotulo="Número de série" valor={det?.serie} />
        <Linha rotulo="Endereço MAC" valor={det?.mac} />
        <Linha rotulo="Câmeras" valor={String(g.canais.length)} />
      </dl>

      {det?.canais && det.canais.length > 0 && (
        <>
          <h3 className="info-sub">Câmeras (stream principal)</h3>
          <table className="info-canais">
            <thead>
              <tr>
                <th>#</th>
                <th>Nome</th>
                <th>Resolução</th>
                <th>Codec</th>
                <th>FPS</th>
                <th>Tecnologias</th>
              </tr>
            </thead>
            <tbody>
              {det.canais.map((c) => {
                const cap = api.capacidadesCanal({ ...g, detalhes: det }, c.numero)
                return (
                  <tr key={c.numero}>
                    <td>{c.numero}</td>
                    <td>{nomeCanal(c.numero) || '—'}</td>
                    <td>{c.resolucao || '—'}</td>
                    <td>{c.codec || '—'}</td>
                    <td>{c.fps || '—'}</td>
                    <td>
                      <Tecnologias cap={{ ...cap, codec: undefined, resolucao: undefined }} />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          <p className="fraco">O estado online de cada câmera não é informado pela API pública do aparelho.</p>
        </>
      )}

      {det?.cameras && det.cameras.length > 0 && (
        <>
          <h3 className="info-sub">Câmeras IP ligadas ao gravador</h3>
          <table className="info-canais">
            <thead>
              <tr>
                <th>#</th>
                <th>Nome</th>
                <th>IP</th>
                <th>Modelo</th>
                <th>Série</th>
                <th>MAC</th>
              </tr>
            </thead>
            <tbody>
              {det.cameras.map((c) => (
                <tr key={c.canal}>
                  <td>{c.canal}</td>
                  <td>{c.nome || '—'}</td>
                  <td>{c.ip || '—'}</td>
                  <td>{c.modelo || '—'}</td>
                  <td>{c.serie || '—'}</td>
                  <td>{c.mac || '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="fraco">Câmeras IP do gravador (NVR). As ligadas por PoE ficam numa rede interna do gravador, acessíveis só através dele.</p>
        </>
      )}

      {det?.atualizadoEm && <p className="fraco">Lido do aparelho em {quando(det.atualizadoEm)}.</p>}
    </section>
  )
}
