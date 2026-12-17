# 0016 — Informações do aparelho no cadastro

## Contexto

O cadastro de um gravador guardava só o que o usuário digita (nome, endereço,
login) e o modelo lido no cadastro. Faltava ver, depois, a identificação do
aparelho: IP, modelo, firmware, número de série, MAC e como cada câmera está
codificando. Isso ajuda a conferir qual equipamento é, a versão de firmware
(para saber se precisa atualizar) e a resolução de cada câmera.

Duas perguntas:

1. **De onde vêm os dados?** Do próprio aparelho, pela API HTTP pública
   (Intelbras) ou pelo ONVIF (outras marcas). Fontes e campos em
   `docs/api-aparelho.md` ("Informações do aparelho").
2. **Ler toda vez ou guardar?** A equipe quer **guardar e sempre atualizar**:
   guardar para aparecer mesmo com o aparelho fora do ar, e reler a cada
   abertura para não ficar desatualizado.

## Decisão

- Nova aba **"Informações"** no painel do gravador (`web/src/Informacoes.tsx`).
  Mostra o endereço (IP e porta) e o protocolo do cadastro, mais a
  identificação lida do aparelho e uma tabela das câmeras (resolução, codec e
  FPS do stream principal).
- Endpoint `GET /api/gravadores/{id}/detalhes`: lê ao vivo, **guarda no cofre**
  (campo `detalhes`, struct `cofre.DetalhesAparelho`) e devolve. Se o aparelho
  não responder, devolve o que está guardado com `atualizado:false` e um aviso,
  para a tela ainda mostrar algo.
- **Pela API HTTP:** fabricante (`getVendor`), modelo (`getDeviceType`),
  hardware (`getHardwareVersion`), firmware (`getSoftwareVersion`, versão +
  build), série (`getSerialNo`, com `getSystemInfo` de reserva), MAC (do grupo
  `Network`, só o `PhysicalAddress`) e, por câmera, a codificação (grupo
  `Encode`). Tudo best-effort: o primeiro pedido prova o login (para na hora se
  falhar, para não gastar logins); os demais, se falharem, são pulados.
- **Pelo ONVIF:** só `GetDeviceInformation` (fabricante, modelo, firmware,
  série, `HardwareId`). Sem MAC nem estado por canal.
- **Estado online por câmera não entra:** a API pública do aparelho não traz
  endpoint documentado de "conectada/offline"; incluir isso exigiria fonte do
  fabricante (fere a sala limpa, ADR 0001/0007). Mostra-se só a codificação
  configurada de cada canal, e a tela diz que o estado online não é informado.

## Consequências

- Dá para ver a ficha do aparelho sem abrir a interface web dele.
- O MAC é lido do grupo `Network`, que tem dados sensíveis (IP, gateway, DNS):
  o código extrai só o `PhysicalAddress` e descarta o resto; nada disso é
  guardado além do MAC.
- Firmware guardado pode ficar velho se o aparelho ficar muito tempo fora do
  ar; a aba relê a cada abertura e tem botão "Atualizar".
- Se um dia aparecer fonte pública para o estado online das câmeras, dá para
  acrescentar à mesma tabela.

## Adendo (2026-12-17): câmeras IP do NVR

A aba Informações também lista as câmeras IP ligadas a um NVR, lidas por
`getCameraAll` ([A] 4.6.25): IP, modelo, série, MAC, nome e protocolo de cada
uma. Fatos e ensaio em `docs/api-aparelho.md`. Decisões ligadas:

- **Senha de câmera não é guardada.** Chegou-se a cogitar colher as senhas das
  câmeras (de `getCameraAll`) para o cofre, para acessá-las direto. Mas no
  ensaio as câmeras eram **PoE**, na rede interna do NVR (`10.1.1.x`,
  inalcançável de fora) e **sem senha** na resposta. Então a ideia foi
  engavetada; o Visor **ignora** o campo de senha que o `getCameraAll` possa
  trazer. Se um dia houver câmeras IP alcançáveis direto na rede, retoma-se a
  discussão (seria decisão nova, ligada à 0006/0013).
- **Estado online ao vivo não entra:** `getCameraState` ([A] 4.6.29) é de API
  mais nova e deu 400 em todo formato no firmware ensaiado (ver api-aparelho).
  Mostra-se só se a câmera está **habilitada** na configuração, não "conectada".
- A sonda `visor diagnosticar --cameras` serve para ensaiar isso num gravador,
  ocultando qualquer senha na saída.
