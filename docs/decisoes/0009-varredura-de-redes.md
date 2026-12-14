# 0009 — Varredura das redes que a pessoa informar

**Status:** Decidido (2026-12-14)

## Contexto

"Buscar na rede" usava só o WS-Discovery em multicast (TTL 1): acha apenas
aparelhos com ONVIF ligado **na mesma rede** deste computador. Na prática os
gravadores ficam em redes roteadas (ex.: uma `10.X.50.0/24` por loja dentro
de um `10.0.0.0/8`, com `192.168.0.0/16` atrás de roteamento), e muitos
estão com o ONVIF desligado.

## Decisão

- A pessoa **digita as redes** a varrer: IP, rede CIDR (bits de host
  ignorados: `192.168.0.1/16` = `192.168.0.0/16`), faixa
  (`10.37.50.1-50`, `10.37.50.1-10.37.51.20`) e curinga por octeto
  (`10.*.50.2`, `10.*.50.0/24`). A tela sugere as redes das interfaces
  deste computador e lembra a última lista (no navegador).
- **Limite de 65.536 endereços por varredura** (um /16) e máscara mínima /8.
  Um `/8` inteiro (16 milhões) é recusado com a sugestão de usar um pedaço
  ou um curinga.
- **Por endereço, nada de login:**
  1. conexão TCP nas portas 80, 554 e 37777, aberta e fechada **sem enviar
     nada** (na 37777, porta do protocolo próprio do fabricante, só se olha
     se está aberta, coerente com a ADR 0005);
  2. se alguma abriu: Probe do WS-Discovery **direto ao endereço** (unicast,
     porta 3702, atravessa roteamento) e um `GET` **sem credenciais** em
     `magicBox.cgi?action=getDeviceType`, só para ler o `realm` do desafio
     (costuma trazer modelo ou série). Sem credencial não há tentativa de
     login errada nem bloqueio de usuário.
  3. entra na lista se a 554 ou a 37777 estiverem abertas, se o ONVIF
     responder, ou se a API responder 401/200.
- 256 endereços ao mesmo tempo, 800 ms por conexão: um /16 sem resposta
  leva uns 3 a 4 minutos. A varredura roda no servidor da tela (uma por vez),
  mostra o progresso e pode ser parada; o resultado sobrevive a recarregar
  a página.
- A tela avisa: varrer só redes que se administra, porque uma varredura
  grande pode disparar alarmes de segurança.
- O botão antigo continua como "Só a rede local (ONVIF)".

## Consequências

- Acha gravadores em outras redes e com ONVIF desligado.
- O tráfego é pequeno, mas visível: um IDS pode ver como varredura de
  portas. Por isso a ação é sempre explícita, com redes digitadas pela
  pessoa, e nunca automática.
