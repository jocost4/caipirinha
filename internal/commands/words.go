package commands

import (
	"math/rand"
	"sync"
)

var gameWords = []WordItem{
	// Comidas & Bebidas
	{"BANANA", "Comida / Fruta Tropical"},
	{"CHOCOLATE", "Comida / Doce Feito de Cacau"},
	{"PIZZA", "Comida / Típica Italiana"},
	{"HAMBURGUER", "Comida / Lanche Fast Food"},
	{"MELANCIA", "Comida / Fruta Doce Refrescante"},
	{"STROGONOFF", "Comida / Prato Russo com Creme de Leite"},
	{"FEIJOADA", "Comida / Prato Típico Brasileiro"},
	{"COXINHA", "Comida / Salgado Popular com Recheio de Frango"},
	{"PASTEL", "Comida / Fritura Típica de Feira"},
	{"BRIGADEIRO", "Comida / O Doce Oficial das Festas Brasileiras"},
	{"CHURRASCO", "Comida / Carnes Assadas na Brasa"},
	{"LASANHA", "Comida / Massa Italiana em Camadas"},
	{"MOQUECA", "Comida / Ensopado de Frutos do Mar Baiano"},
	{"SUSHI", "Comida / Culinária Tradicional Japonesa"},
	{"CAIPIRINHA", "Bebida / Drinque Típico do Brasil"},
	{"CAPPUCCINO", "Bebida / Café Italiano com Espuma de Leite"},
	{"ACAI", "Comida / Fruta Roxa Saudável da Amazônia"},
	{"PUDIM", "Comida / Sobremesa com Calda Dourada de Caramelo"},
	{"CROISSANT", "Comida / Pão Folhado Macio da França"},
	{"GUACAMOLE", "Comida / Pasta Mexicana Feita com Abacate"},

	// Tecnologia & Internet
	{"COMPUTADOR", "Tecnologia / Máquina Eletrônica de Processamento"},
	{"TECLADO", "Tecnologia / Periférico com Letras e Números"},
	{"CELULAR", "Tecnologia / Telefone Móvel Inteligente"},
	{"ALGORITMO", "Tecnologia / Sequência Lógica de Instruções"},
	{"SERVIDOR", "Tecnologia / Computador Dedicado a Serviços na Nuvem"},
	{"FIREWALL", "Tecnologia / Barreira de Segurança de Redes"},
	{"BLUETOOTH", "Tecnologia / Comunicação sem Fio de Curto Alcance"},
	{"PROCESSADOR", "Tecnologia / A Unidade Central de Processamento (CPU)"},
	{"FIBRAOTICA", "Tecnologia / Transmissão de Internet na Velocidade da Luz"},
	{"MICROFONE", "Tecnologia / Transdutor que Captura Voz e Sons"},
	{"WHATSAPP", "Aplicativo / Mensageiro Mais Usado no Brasil"},
	{"YOUTUBE", "Aplicativo / Maior Plataforma de Vídeos do Mundo"},
	{"SPOTIFY", "Aplicativo / Serviço de Streaming de Músicas e Podcasts"},
	{"INSTAGRAM", "Aplicativo / Rede Social Focada em Fotos e Reels"},
	{"NETFLIX", "Aplicativo / Gigante do Streaming de Filmes e Séries"},
	{"CRIPTOGRAFIA", "Tecnologia / Codificação de Dados Confidenciais"},
	{"ROTEADOR", "Tecnologia / Aparelho que Gerencia e Roteia Wi-Fi"},

	// Filmes, Séries & Cultura Pop
	{"MATRIX", "Cinema / Realidade Simulada e a Pílula Vermelha"},
	{"AVATAR", "Cinema / O Mundo Exótico de Pandora e os Na-vi"},
	{"TITANIC", "Cinema / O Trágico Naufrágio e a Porta de Madeira"},
	{"CORINGA", "Cinema / O Maior Vilão Palhaço de Gotham City"},
	{"INTERESTELAR", "Cinema / Viagem Temporal através de um Buraco de Minhoca"},
	{"VINGADORES", "Cinema / A Equipe dos Heróis Mais Poderosos da Terra"},
	{"BATMAN", "Cinema / O Vigilante Encapuzado Milionário"},
	{"HARRYPOTTER", "Cinema / O Menino que Sobreviveu na Escola de Magia"},
	{"STARWARS", "Cinema / Batalhas Galácticas e Mestres Jedi"},
	{"GLADIADOR", "Cinema / Batalhas Épicas na Arena do Coliseu de Roma"},
	{"BREAKINGBAD", "Série / Professor Walter White e o Tráfico Químico"},
	{"PEAKYBLINDERS", "Série / Thomas Shelby e as Lâminas nas Boinas"},
	{"STRANGERTHINGS", "Série / O Monstro Demogorgon e a Garota Eleven"},

	// Anime & Games
	{"NARUTO", "Anime / O Garoto Órfão que Sonhava em ser Hokage"},
	{"GOKU", "Anime / Guerreiro Saiyajin que Faz o Kamehameha"},
	{"PIKACHU", "Anime / Monstrinho Amarelo que Dá Choque do Trovão"},
	{"LUFFY", "Anime / Capitão Pirata que Quer Achar o One Piece"},
	{"VEGETA", "Anime / O Orgulhoso Príncipe dos Saiyajins"},
	{"MINECRAFT", "Games / O Jogo Mais Vendido Feito de Blocos Cúbicos"},
	{"POKEMON", "Games / Jornada para Capturar e Treinar Criaturas"},
	{"FORTNITE", "Games / Jogo de Tiro e Construções Rápidas"},
	{"ZELDA", "Games / A Jornada Épica de Link no Reino de Hyrule"},
	{"SONIC", "Games / O Famoso Ouriço Azul e Seus Anéis Dourados"},

	// Animais & Natureza
	{"DINOSSAURO", "Animal / Répteis Colossais que Dominavam a Terra Pré-histórica"},
	{"GIRAFA", "Animal / Mamífero Herbívoro de Pescoço Extremamente Longo"},
	{"ELEFANTE", "Animal / O Maior Mamífero Terrestre com Presas e Tromba"},
	{"TUBARAO", "Animal Marinho / O Grande Predador com Dentes Afiadíssimos"},
	{"CAMALEAO", "Animal / Réptil Famoso por sua Habilidade de Camuflagem"},
	{"ORNITORRINCO", "Animal / Mamífero Venenoso que Bota Ovos e Tem Bico de Pato"},
	{"GORILA", "Animal / Maior Primata do Mundo Nativo das Florestas Africanas"},
	{"RINOCERONTE", "Animal / Gigante Blindado com um Chifre Rígido de Queratina"},
	{"LEOPARDO", "Animal / Felino Letal Conhecido por Escalar com suas Presas"},
	{"HIPOPOTAMO", "Animal / Mamífero Pesado e Agressivo dos Rios Africanos"},
	{"PANGOLIM", "Animal / O Único Mamífero do Mundo com Escamas de Proteção"},
	{"FLAMINGO", "Animal / Ave Elegante de Penas Cor-de-rosa que Fica numa Perna Só"},
	{"GOLFINHO", "Animal Marinho / Mamífero Amigável Conhecido por Alta Inteligência"},
	{"CROCODILO", "Animal / Grande Réptil Anfíbio com Mordida Mortal"},
	{"BORBOLETA", "Animal / Inseto Voador Colorido que Passa por Metamorfose"},
	{"TAMANDUA", "Animal / Mamífero Brasileiro que Devora Cupins com Língua Longa"},
	{"CAPIVARA", "Animal / O Maior Roedor do Planeta Muito Calmo e Amigável"},

	// Países & Lugares
	{"BRASIL", "Geografia / O Gigante da América do Sul e Maior Produtor de Café"},
	{"JAPAO", "Geografia / Arquipélago no Oriente Conhecido como Terra do Sol Nascente"},
	{"ALEMANHA", "Geografia / Nação Europeia Conhecida pela Oktoberfest e Engenharia"},
	{"CANADA", "Geografia / Segundo Maior País em Área Territorial com Clima Frio"},
	{"AUSTRALIA", "Geografia / País-continente da Oceania Famoso por Cangurus e Coalas"},
	{"MADAGASCAR", "Geografia / Quarta Maior Ilha do Mundo Rica em Lêmures"},
	{"PORTUGAL", "Geografia / Nação Europeia Berço dos Grandes Navegadores"},
	{"ARGENTINA", "Geografia / País Sul-americano dos Pampas, Tango e Maradona"},
	{"EGITO", "Geografia / País do Nordeste da África Onde Ficam as Três Grandes Pirâmides"},
	{"ITALIA", "Geografia / País no Formato de Bota com Rica História no Império Romano"},
	{"PARIS", "Geografia / A Cidade Luz Capital Mundial da Moda e Gastronomia"},
	{"TOQUIO", "Geografia / Uma das Cidades Mais Populosas e Futuristas do Mundo"},
	{"SALVADOR", "Geografia / Primeira Capital Histórica do Brasil e Pelourinho"},
	{"AMAZONAS", "Geografia / Maior Estado Brasileiro Coberto pela Floresta Amazônica"},

	// Profissões
	{"ASTRONAUTA", "Profissão / Especialista Treinado para Viagens ao Espaço Sideral"},
	{"ARQUITETO", "Profissão / Profissional que Planeja e Desenha Ambientes e Edifícios"},
	{"ENGENHEIRO", "Profissão / Aplica a Ciência e a Matemática para Construir Soluções"},
	{"ARQUEOLOGO", "Profissão / Cientista que Escava e Analisa Vestígios de Civilizações Antigas"},
	{"PSIQUIATRA", "Profissão / Médico Especializado na Saúde Mental e Emocional"},
	{"ASTRONOMO", "Profissão / Pesquisador que Observa as Galáxias e Corpos Celestes"},
	{"BOMBEIRO", "Profissão / Profissional Heroico que Combate Incêndios e Faz Resgates"},
	{"JORNALISTA", "Profissão / Investiga Fatos e Noticia Acontecimentos ao Público"},
	{"CIRURGIAO", "Profissão / Médico Altamente Qualificado em Procedimentos Operatórios"},
	{"PROGRAMADOR", "Profissão / Escreve Linhas de Código para Criar Tecnologias e Apps"},
	{"DETETIVE", "Profissão / Investiga Casos Misteriosos e Pistas Criminais"},

	// Conceitos & Mistérios
	{"PARADOXO", "Conceito / Pensamento Lógico Aparentemente Incoerente ou Contraditório"},
	{"LABIRINTO", "Conceito / Estrutura Intrincada de Múltiplos Caminhos Fechados"},
	{"GRAVIDADE", "Ciência / Força Fundamental da Física que nos Mantém no Solo"},
	{"METAMORFOSE", "Natureza / Transformação Estrutural Completa na Vida de um Ser Vivo"},
	{"HORIZONTE", "Natureza / Linha Imaginária Onde Céu e Terra Parecem se Encontrar"},
	{"NOSTALGIA", "Sentimento / Doce Saudade e Apego Emocional às Lembranças do Passado"},
	{"RESILIENCIA", "Comportamento / Habilidade Psicológica de Superar Crises e Renascer Forte"},
	{"RELATIVIDADE", "Física / Famosa Teoria Espaço-temporal Desenvolvida por Einstein"},
	{"ECLIPSE", "Astronomia / Bloqueio Total ou Parcial da Luz de um Astro por Outro"},
	{"GALAXIA", "Astronomia / Agrupamento Cósmico de Bilhões de Estrelas, Planetas e Gases"},
}

type WordDeck struct {
	sync.Mutex
	order []int
	index int
}

var globalWordDeck = &WordDeck{}

func getRandomWordNoRepeat() WordItem {
	globalWordDeck.Lock()
	defer globalWordDeck.Unlock()

	n := len(gameWords)
	if len(globalWordDeck.order) != n || globalWordDeck.index >= n {
		globalWordDeck.order = rand.Perm(n)
		globalWordDeck.index = 0
	}
	item := gameWords[globalWordDeck.order[globalWordDeck.index]]
	globalWordDeck.index++
	return item
}
