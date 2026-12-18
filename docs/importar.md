# Importar a lista de gravadores

O Visor importa muitos gravadores de uma vez a partir de um arquivo
**JSON** (botão **Importar lista** na aba Gravadores). Depois de ler o
arquivo, o Visor mostra a lista para você **marcar quais importar** (com um
"Selecionar todos"). Cada escolhido é conferido no aparelho como no
cadastro normal — uma tentativa só de login, para não bloquear o usuário —
e, se passar, vai para o cofre cifrado. Os que falharem aparecem no
relatório, separados por motivo.

Com um arquivo **cifrado** (exportado pelo Visor), a tela pede a senha e
mostra só **nome e endereço** de cada gravador para você escolher — a
**senha nunca sai do servidor**: a decifragem e a importação acontecem lá,
e a prévia devolve apenas o que identifica cada um. A exportação também
deixa escolher **quais gravadores** levar no arquivo.

Por que não o arquivo do SIM Play: a exportação dele é um ZIP cifrado cuja
senha é a que você digita **mais um segredo embutido no programa** (ver
[ADR 0013](decisoes/0013-uso-interno-e-importar-simplay.md)), então não dá
para abrir por fora sem desmontar o programa — o que a sala limpa proíbe.
A lista sai do seu próprio sistema de cadastro/inventário de gravadores.

## Exportar (levar para outro Visor)

No mesmo painel, **Exportar os atuais** baixa os gravadores do cofre num
arquivo **cifrado com uma senha** que você escolhe (PBKDF2-SHA256 +
AES-256-GCM, a mesma cifra do cofre). Ao importar esse arquivo em outro
Visor, ele pede a mesma senha. As senhas dos gravadores nunca ficam em
texto no arquivo; mesmo assim, guarde a senha da exportação, pois sem ela o
arquivo não abre.

O arquivo gerado pelo script é texto puro e também é
importável direto — mas por ter as senhas em claro, apague-o depois de
usar.

## Formato do arquivo

```json
{
  "versao": 1,
  "gravadores": [
    {
      "nome": "Loja Centro",
      "endereco": "192.168.1.10",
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

## Gerar a lista (exemplo)

O JSON é fácil de montar a partir de qualquer inventário (banco de dados,
planilha, script). Abaixo um exemplo com PostgreSQL; **troque os nomes de
tabela e coluna pelos do seu sistema**. Rode no seu servidor, sem passar
pela tela do Visor nem por terceiros:

```sh
psql "$DSN" -X -t -A -o gravadores.json -f gerar-lista.sql
```

`gerar-lista.sql`:

```sql
-- Um gravador por linha, com uma credencial cada. Ajuste ao seu esquema.
SELECT json_build_object(
  'versao', 1,
  'gravadores', coalesce(json_agg(json_build_object(
    'nome', d.nome,
    'endereco', d.ip,
    'usuario', d.usuario,
    'senha', d.senha,
    'modelo', coalesce(d.modelo, ''),
    'protocolo', CASE WHEN lower(coalesce(d.marca, '')) LIKE 'intelbras%'
                      OR d.marca IS NULL THEN '' ELSE 'onvif' END
  )), '[]'::json)
)
FROM gravadores d
WHERE d.ativo;
```

- Marcas que não começam com "Intelbras" saem como `protocolo: "onvif"`;
  a varredura e o cadastro normal ajudam a acertar casos soltos.
- Gravadores sem usuário ou senha ficam de fora; cadastre-os à parte.
