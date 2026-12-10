package idioma

func init() {
	for es, en := range fronterasTextos {
		textos[es] = en
	}
}

var fronterasTextos = map[string]string{
	"frontera rota · %s importa %s · usa %s":                                                        "broken boundary · %s imports %s · use %s",
	"frontera rota · %s importa %s · el núcleo compartido no importa otros módulos":                 "broken boundary · %s imports %s · shared kernel cannot import other modules",
	"fronteras sin verificar en %s · revisa a mano que no crucen módulos":                           "unchecked boundaries in %s · review manually that they do not cross modules",
	"dueño de los datos sin verificar · ningún chequeo impide que un módulo lea o escriba tablas de otro": "data ownership unchecked · no check stops a module from reading or writing another's tables",
	"%d fronteras rotas":                                                                            "%d broken boundaries",
}
