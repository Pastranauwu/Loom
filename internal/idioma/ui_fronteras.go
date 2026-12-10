package idioma

func init() {
	for es, en := range fronterasTextos {
		textos[es] = en
	}
}

var fronterasTextos = map[string]string{}
