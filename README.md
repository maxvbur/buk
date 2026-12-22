# lombada

Sua estante no terminal. Cada livro é um `.md` dentro da vault do Obsidian, então o backup da vault já leva tudo.

## Instalar

<!--gh-->
**Windows** (PowerShell):

```powershell
irm https://raw.githubusercontent.com/maxvbur/lombada/main/install.ps1 | iex
```

**Linux**:

```sh
curl -fsSL https://raw.githubusercontent.com/maxvbur/lombada/main/install.sh | sh
```

Abre um terminal novo e digita `lombada`. Pra atualizar: `lombada atualiza`.

Se baixou o arquivo na mão:
<!--/gh-->
Abre o terminal na pasta onde baixou e roda uma vez:

- **Windows** (PowerShell): `.\lombada.exe instala`
- **Linux**: `chmod +x lombada && ./lombada instala`

Depois é só abrir um terminal novo e digitar `lombada`. Pra atualizar, roda o `instala` da versão nova. No Windows ele fica em `%LOCALAPPDATA%\Programs\lombada` e entra no PATH do seu usuário; no Linux vai pra `~/.local/bin`.

Capa em alta precisa do Windows Terminal 1.22 ou mais novo; nos outros ela aparece em blocos.

## Comandos

| comando | o que faz |
|---|---|
| `lombada` | abre a estante |
| `lombada demo` | passeio com livros de mentirinha, não toca na vault |
| `lombada add "duna"` | abre já procurando |
| `lombada p 78` | marca a página do livro atual (`+15` e `40%` também) |
| `lombada status` | uma linha, boa pro prompt |
| `lombada testa 978...` | mostra o que cada base respondeu |
| `lombada json` | tudo em JSON |

Dentro do app, `ctrl+p` abre os comandos e pula pra qualquer livro. `T` troca o tema vendo na hora. `?` mostra as teclas.

## Formato da nota

```markdown
---
titulo: A Hora da Estrela
autor: Clarice Lispector
paginas: 88
pagina: 23
status: lendo
nota:
capa: https://...
genero: [novela]
inicio: 2026-12-22
fim:
tags: [livro]
---

## Diário
- 2026-12-22 · p. 0 → 23 · 25 min

## Citações

> frase (p. 12)
```

- `status`: `quero-ler`, `lendo`, `pausado`, `lido`, `abandonado`, `nao-vou-ler`
- **Não vou ler:** `x` esconde o livro que você tem mas não vai ler (de novo traz de volta), `X` mostra os escondidos. Eles somem da estante, da contagem e da fila, mas a busca `/` acha. Etiqueta "não vou ler" no Libib, ou prateleira `nao-vou-ler` no Goodreads, já chega escondida.
- `capa`: URL, `[[anexo.png]]` ou caminho. O app guarda uma cópia da capa em `Livros/capas` e aponta a nota pra ela, então a imagem entra no backup da vault. Sem capa, ele procura pelo ISBN ou por título e autor, e só usa se os dois baterem. `b` mostra todas as que existem nas bases.
- Toda nota na pasta escolhida conta como livro. Fora dela, só as que têm a tag `livro`.
- Chaves em inglês (`title`, `author`, `totalPage`, `cover`...) também são lidas.
- Releu? A leitura antiga vai pra `## Leituras anteriores` e continua contando.
- `u` desfaz a última ação, menos se você mexeu na nota depois. Livro recém-adicionado vai pra `.trash`, a lixeira do Obsidian.
- O app só altera a linha que precisa; o resto da nota fica intacto.

## Lombadas

`v` na estante mostra os livros de lado, arrumados por cor. Os favoritos (5 estrelas) e o que você tá lendo ficam de frente.

A lombada é desenhada com as cores da capa. Pra usar a **de verdade**, fotografa, recorta só a lombada e joga em `Livros/lombadas` com o nome do livro ou o ISBN (`dom casmurro.jpg`). A grossura sai da foto. O formato sai da capa: livro quadrado fica quadrado e mais baixo na estante. `l` num livro abre a câmera do celular já nele, ou aceita o caminho da foto. Não gostou? `l` de novo e "tirar a foto": volta a lombada desenhada (`u` desfaz).

**Com o celular:** aperta `C` (ou `lombada fotos`), aponta a câmera pro QR e vai fotografando. A página acha a lombada, você ajusta os cantos, e a foto cai direto na vault. Com **fotografar a prateleira**, uma foto só serve pra vários: cerca a fileira com os quatro cantos, ele separa as lombadas, e você toca em cada uma e diz qual livro é. Tudo fica na sua rede: o servidor só existe com a tela aberta e o link muda toda vez. O celular precisa estar no mesmo Wi-Fi, e na primeira vez o Windows pergunta do firewall (libera em redes privadas).

## Busca

Pode misturar título e autor em qualquer ordem e errar a digitação: `orwel revolucao bixos` acha *A Revolução dos Bichos*. Vale também pra busca da estante e pro `ctrl+p`.

## Vir do Goodreads ou do Libib

**Libib:** no site, *Settings → Collections → Export Collection Data (csv)*, uma coleção por vez. **Goodreads:** no computador, *My Books → Import and export → Export Library*. Com o CSV em Downloads, roda `lombada importa` (ou `i` no app). Vêm status, nota, data de fim, páginas, ISBN, resenha e suas prateleiras como gênero. Livro que já existe não é tocado, então dá pra repetir quando escanear mais. O CSV não traz capa nem a página em que você parou.

## Livro que não aparece na busca

Cola na busca o link do livro no site de uma livraria. O app lê título, autor, capa e páginas que a página publica. Algumas lojas bloqueiam programas; aí é `ctrl+n` e pôr na mão.

## Capas da Amazon

Livro com ISBN pega a capa da Amazon primeiro; se ela não tiver, vai nas outras bases. Pra trocar as que você já tem: `ctrl+p`, "trocar capas pelas da Amazon" (`u` desfaz tudo). Em um livro só: `b`, e `u` ali dentro aceita o link da página do livro. Trocou o arquivo da capa por fora? `r` relê.

## Internet

Pela busca, o que você digita vai pro Open Library e Apple Books. Se o resultado vier fraco, a Wikipédia ajuda a corrigir a digitação e a livraria Bertrand é a última tentativa. ISBN vai ainda pra base do país: BrasilAPI (Brasil), Biblioteca Nacional de Portugal ou da Alemanha. A capa automática manda ISBN, título e autor; pra Amazon vai só o ISBN, e só a imagem é baixada. Se você colar um link, ele abre aquela página. Mais nada sai do seu PC.

O Google Books costuma recusar quem não tem chave. Se quiser ligar ele, cria uma chave grátis da "Books API" no Google Cloud e põe `"google_key": "..."` no `config.json` (o caminho aparece no `lombada ajuda`).

## Compilar

Go 1.26+, fontes em `fonts/` (SIL OFL) e dependências já em `vendor/`: `go build`
