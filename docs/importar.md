# Importar a lista de gravadores

O Visor importa muitos gravadores de uma vez a partir de um arquivo
**JSON** (botão **Importar lista** na aba Gravadores). Cada gravador é
conferido no aparelho como no cadastro normal — uma tentativa só de login,
para não bloquear o usuário — e, se passar, vai para o cofre cifrado. Os
que falharem aparecem no relatório, separados por motivo.

Por que não o arquivo do SIM Play: a exportação dele é um ZIP cifrado cuja
senha é a que você digita **mais um segredo embutido no programa** (ver
[ADR 0013](decisoes/0013-uso-interno-e-importar-simplay.md)), então não dá
para abrir por fora sem desmontar o programa — o que a sala limpa proíbe.
A lista limpa sai do **Argos**, que já tem os gravadores.

## Exportar (levar para outro Visor)

No mesmo painel, **Exportar os atuais** baixa os gravadores do cofre num
arquivo **cifrado com uma senha** que você escolhe (PBKDF2-SHA256 +
AES-256-GCM, a mesma cifra do cofre). Ao importar esse arquivo em outro
Visor, ele pede a mesma senha. As senhas dos gravadores nunca ficam em
texto no arquivo; mesmo assim, guarde a senha da exportação, pois sem ela o
arquivo não abre.

O arquivo gerado a partir do Argos (acima) é texto puro e também é
importável direto — mas por ter as senhas em claro, apague-o depois de
usar.

## Formato do arquivo

```json
{
  "versao": 1,
  "gravadores": [
    {
      "nome": "Loja 37",
      "endereco": "10.37.50.2",
      "portaHttp": 80,
      "portaRtsp": 554,
      "usuario": "admin",
      "senha": "a-senha-do-dvr",
      "modelo": "MHDX 1016",
      "protocolo": ""
    }
  ]
}
```

- `endereco`, `usuario` e `senha` são obrigatórios. `portaHttp` (padrão 80),
  `portaRtsp` (padrão 554), `nome`, `modelo`, `protocolo` e `seguro` são
  opcionais.
- `seguro`: `true` para aparelho em modo seguro (API por HTTPS e vídeo por
  RTSP sobre TLS); sem ele, o Visor detecta sozinho se a API
  HTTP responder 404.
- `protocolo`: `""` para a API HTTP (Intelbras) ou `"onvif"` para as demais
  marcas.
- O `modelo` e as câmeras vêm do próprio aparelho; o do arquivo é só um
  rótulo até a conferência.
- Um gravador com o mesmo `endereco` de um já cadastrado é **atualizado**
  (nome, usuário e senha), não duplicado.

> O arquivo tem as **senhas dos gravadores**: guarde-o num lugar seguro e
> apague depois de importar. O Visor não registra senha em log nem no
> relatório.

## Gerar a lista a partir do Argos

A consulta abaixo monta o JSON direto do banco do Argos (tabelas `dvrs`,
`dvr_cameras` e `dvr_credenciais`). Rode no servidor do Argos, trocando a
conexão pela sua. Ela **não passa pela tela do Visor nem por terceiros**.

```sh
psql "$ARGOS_DSN" -X -t -A -o gravadores.json -f gerar-lista.sql
```

`gerar-lista.sql`:

```sql
-- Uma credencial por DVR (a visível ao operador, senão a mais recente).
WITH cred AS (
  SELECT DISTINCT ON (dvr_id) dvr_id, usuario, senha
  FROM argos.dvr_credenciais
  ORDER BY dvr_id, visivel_operador DESC, updated_at DESC
),
-- Quantos DVRs a filial tem, para só repetir o número quando precisa.
qtd AS (
  SELECT filial_numero, count(*) AS n FROM argos.dvrs WHERE ativa GROUP BY filial_numero
)
SELECT json_build_object(
  'versao', 1,
  'gravadores', coalesce(json_agg(json_build_object(
    'nome', f.nome || CASE WHEN q.n > 1 THEN ' · ' || d.numero ELSE '' END,
    'endereco', d.ip,
    'usuario', c.usuario,
    'senha', c.senha,
    'modelo', coalesce(d.modelo, ''),
    'protocolo', CASE WHEN lower(coalesce(d.marca, '')) LIKE 'intelbras%' OR d.marca IS NULL THEN '' ELSE 'onvif' END
  ) ORDER BY d.filial_numero, d.numero), '[]'::json)
)
FROM argos.dvrs d
JOIN argos.filiais f ON f.numero = d.filial_numero
JOIN qtd q ON q.filial_numero = d.filial_numero
JOIN cred c ON c.dvr_id = d.id
WHERE d.ativa;
```

- Só gravadores `ativa`. Para incluir todos, tire o `WHERE d.ativa` (e o
  filtro na CTE `qtd`).
- Marcas que não começam com "Intelbras" saem como `protocolo: "onvif"`.
  Confira: a varredura e o cadastro normal ajudam a acertar casos soltos.
- DVRs sem credencial no Argos ficam de fora (o `JOIN cred` os remove);
  cadastre-os à parte.
