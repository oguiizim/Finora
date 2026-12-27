package categorymatch

// CreditNameSQL is only called with a trusted SQL column identifier.
func CreditNameSQL(column string) string {
	return `lower(replace(replace(replace(replace(replace(replace(trim(` + column + `),'Ã','a'),'ã','a'),'É','e'),'é','e'),'Í','i'),'í','i')) IN ('cartao de credito','cartao','credito')`
}
