# Coleção Finora para Bruno

Abra esta pasta como coleção no Bruno e selecione **Local**, **Dev** ou
**Testes**. Local e Dev usam inicialmente `http://localhost:8080`. O endereço
de Testes está vazio: preencha `base_url` com a URL da API de testes antes de
enviar requisições. Cada ambiente contém apenas essa variável. Aplique as
migrations ao banco adequado e inicie o backend antes de testar.

1. Em **Autenticacao**, edite os dados de **Registrar** ou **Entrar** e execute
   a requisição. Os cookies da sessão são guardados pelo Bruno; mantenha o
   armazenamento de cookies habilitado. **Renovar sessao** atualiza os cookies.
2. Use as pastas para chamar os endpoints disponíveis. Os IDs `1` nas URLs e
   nos corpos são exemplos: substitua-os pelos IDs retornados pela API. A
   criação de categoria não retorna ID; use **Categorias / Listar** para
   encontrá-lo.
3. Para registrar uma ocorrência recorrente, altere `occurrence_date` no corpo
   da requisição para uma data válida da recorrência no mês atual, em
   `AAAA-MM-DD`.

Os valores monetários nos exemplos estão em centavos. As datas de movimentação
e recorrência são exemplos e podem ser alteradas nos corpos JSON. As requisições
de exclusão e desativação alteram dados; confira o ID e o ambiente selecionado
antes de executá-las. As pastas **Compras** e **Faturas** cobrem os fluxos de
cartão. Ajuste os IDs, datas e valores dos exemplos; use uma chave de
idempotência diferente para cada novo pagamento ou estorno. Repita a mesma
chave apenas para repetir a mesma operação. O estorno representa uma devolução
em dinheiro já recebida. Consulte [as regras do módulo](../back/CARTOES.md).
