package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

// The routes the tools call, by the key Route.key gives them.
const (
	meRoute         = "GET /api/v1/me"
	queuesRoute     = "GET /api/v1/queues"
	ticketsRoute    = "GET /api/v1/tickets"
	overviewRoute   = "GET /api/v1/tickets/overview"
	ticketRoute     = "GET /api/v1/tickets/{id}"
	articlesRoute   = "GET /api/v1/tickets/{id}/articles"
	openRoute       = "POST /api/v1/tickets"
	writeRoute      = "POST /api/v1/tickets/{id}/articles"
	changeRoute     = "PUT /api/v1/tickets/{id}"
	knowledgeRoute  = "GET /api/v1/faq/articles"
	statesRoute     = "GET /api/v1/ticket-states"
	prioritiesRoute = "GET /api/v1/ticket-priorities"
	typesRoute      = "GET /api/v1/ticket-types"
	assigneesRoute  = "GET /api/v1/tickets/assignees"
	contactsRoute   = "GET /api/v1/contacts"
)

// tool is one thing an assistant may do: what it is called and told, the
// arguments it takes as a JSON Schema, what it promises about the world, the
// routes it calls, and how.
type tool struct {
	name, title, description string

	input map[string]any

	readOnly, destructive, idempotent bool

	routes []string
	run    func(e *endpoint, r *http.Request, arguments json.RawMessage) (json.RawMessage, *refusal)
}

// tools are the tools offered, about the tickets the caller works on and
// nothing else. Deleting a ticket is not among them: an assistant that misread
// a request can be corrected after any of these, and after that one it cannot.
func tools() []tool {
	return []tool{
		{
			name:  "list_queues",
			title: "List queues",
			description: "Lists the queues your roles reach: id, name, the queue it sits under, and whether " +
				"you only read its tickets or also work on them. A ticket is opened in a queue you work in.",
			input:    object(nil, map[string]any{}),
			readOnly: true,
			routes:   []string{queuesRoute},
			run:      plain(queuesRoute),
		},
		{
			name:  "list_tickets",
			title: "List tickets",
			description: "Lists the tickets in the queues you reach, the most recently changed first, a page at a " +
				"time; totalCount says how many there are in all. Narrowed by words in the title or the number, " +
				"by words in what the tickets say, by queue, by state, by owner - an id, \"me\" or \"none\" for those " +
				"nobody owns - and to those somebody still has to do something about.",
			input: object(nil, map[string]any{
				"search": textProperty("Only the tickets whose title or number holds these words."),
				"text": textProperty("Only the tickets saying each of these words, in the title, the number or an " +
					"article's subject, text or addresses; an asterisk in a word stands for anything."),
				"queueId":    idProperty("Only the tickets in this queue, by its id from list_queues."),
				"state":      textProperty("Only the tickets in these states: ids from list_ticket_states, separated by commas."),
				"owner":      textProperty("Only the tickets this agent owns: an id from list_assignees, \"me\", or \"none\" for those nobody owns."),
				"unfinished": map[string]any{"type": "boolean", "description": "Only the tickets not finished."},
				"limit":      countProperty("How many to list, at most 200; 50 if not given.", 1, 200),
				"page":       countProperty("Which page, counting from 1.", 1, 0),
			}),
			readOnly: true,
			routes:   []string{ticketsRoute},
			run: func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
				var args struct {
					Search     string `json:"search"`
					Text       string `json:"text"`
					QueueID    uint   `json:"queueId"`
					State      string `json:"state"`
					Owner      string `json:"owner"`
					Unfinished bool   `json:"unfinished"`
					Limit      uint   `json:"limit"`
					Page       uint   `json:"page"`
				}

				if refused := decode(raw, &args); refused != nil {
					return nil, refused
				}

				unfinished := ""
				if args.Unfinished {
					unfinished = "true"
				}

				return e.call(r, apiCall{route: ticketsRoute, query: queryOf(
					"q", args.Search, "text", args.Text, "queue", number(args.QueueID), "state", args.State,
					"owner", args.Owner, "unfinished", unfinished, "limit", number(args.Limit),
					"page", number(args.Page))})
			},
		},
		{
			name:  "get_overview",
			title: "Get the overview",
			description: "Counts the tickets in the queues you reach: open, new, yours, without an owner, " +
				"overdue for their service level, and finished in the recent days, with the same counts per queue.",
			input:    object(nil, map[string]any{}),
			readOnly: true,
			routes:   []string{overviewRoute},
			run:      plain(overviewRoute),
		},
		{
			name:  "get_ticket",
			title: "Read a ticket",
			description: "Reads one ticket by its id: its number, title, queue, state, priority, type, owner, " +
				"customer and what its service level owes, and when.",
			input: object([]string{"id"}, map[string]any{
				"id": idProperty("The ticket, by its id from list_tickets."),
			}),
			readOnly: true,
			routes:   []string{ticketRoute},
			run:      byID(ticketRoute),
		},
		{
			name:  "read_ticket_articles",
			title: "Read a ticket's conversation",
			description: "Reads what was written in one ticket, oldest first: who wrote each article, by which " +
				"channel, whether the customer sees it, the time noted with it, its subject and its text.",
			input: object([]string{"id"}, map[string]any{
				"id": idProperty("The ticket, by its id from list_tickets."),
			}),
			readOnly: true,
			routes:   []string{articlesRoute},
			run:      byID(articlesRoute),
		},
		{
			name:  "search_knowledge_base",
			title: "Search the knowledge base",
			description: "Finds the knowledge base's articles holding the words given, as you may read them: " +
				"their title, question and answer.",
			input: object([]string{"search"}, map[string]any{
				"search": textProperty("The words to look for."),
			}),
			readOnly: true,
			routes:   []string{knowledgeRoute},
			run: func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
				var args struct {
					Search string `json:"search"`
				}

				if refused := decode(raw, &args); refused != nil {
					return nil, refused
				}

				if args.Search == "" {
					return nil, missing("search")
				}

				return e.call(r, apiCall{route: knowledgeRoute, query: queryOf("q", args.Search)})
			},
		},
		{
			name:  "list_ticket_states",
			title: "List the states",
			description: "Lists the states a ticket can be in: id, name, type - new, open, pending-reminder, " +
				"pending-auto, closed, removed or merged - and whether it is still offered. A state no longer " +
				"offered is not chosen anew, and merged is reached by merging, never chosen.",
			input:    object(nil, map[string]any{}),
			readOnly: true,
			routes:   []string{statesRoute},
			run:      plain(statesRoute),
		},
		{
			name:        "list_ticket_priorities",
			title:       "List the priorities",
			description: "Lists the priorities a ticket can have: id, name and whether it is still offered.",
			input:       object(nil, map[string]any{}),
			readOnly:    true,
			routes:      []string{prioritiesRoute},
			run:         plain(prioritiesRoute),
		},
		{
			name:        "list_ticket_types",
			title:       "List the types",
			description: "Lists the types a ticket can be of: id, name and whether it is still offered.",
			input:       object(nil, map[string]any{}),
			readOnly:    true,
			routes:      []string{typesRoute},
			run:         plain(typesRoute),
		},
		{
			name:  "list_assignees",
			title: "List who may own a ticket",
			description: "Lists the agents a ticket in one queue may be given to as its owner: id and name. " +
				"An account out of use is not among them.",
			input: object([]string{"queueId"}, map[string]any{
				"queueId": idProperty("The queue the ticket is in, by its id from list_queues."),
			}),
			readOnly: true,
			routes:   []string{assigneesRoute},
			run: func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
				var args struct {
					QueueID uint `json:"queueId"`
				}

				if refused := decode(raw, &args); refused != nil {
					return nil, refused
				}

				if args.QueueID == 0 {
					return nil, missing("queueId")
				}

				return e.call(r, apiCall{route: assigneesRoute, query: queryOf("queue", number(args.QueueID))})
			},
		},
		{
			name:  "find_contacts",
			title: "Find a customer",
			description: "Finds the customers' contacts who hold every word given - in their name, an address, a " +
				"telephone number, where they are, the comment or their organisation: id, name, address and the " +
				"organisation they are at. A ticket is opened for a customer by the contact's id.",
			input: object([]string{"search"}, map[string]any{
				"search": textProperty("Words to find them by, of the name or anything else they hold; an asterisk stands for anything."),
			}),
			readOnly: true,
			routes:   []string{contactsRoute},
			run: func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
				var args struct {
					Search string `json:"search"`
				}

				if refused := decode(raw, &args); refused != nil {
					return nil, refused
				}

				if args.Search == "" {
					return nil, missing("search")
				}

				return e.call(r, apiCall{route: contactsRoute, query: queryOf("q", args.Search, "sort", "relevance")})
			},
		},
		{
			name:  "open_ticket",
			title: "Open a ticket",
			description: "Opens a ticket in a queue you work in, its first article the text given. It starts new, " +
				"normal and unclassified unless told otherwise, for a customer where one is named.",
			input: object([]string{"title", "queueId", "body"}, map[string]any{
				"title":      textProperty("What the ticket is about, in a line."),
				"queueId":    idProperty("The queue it is opened in, by its id from list_queues."),
				"body":       textProperty("Its first article: what happened, or what was asked."),
				"contactId":  idProperty("The customer it is for, by their contact's id from find_contacts."),
				"priorityId": idProperty("Its priority, by its id from list_ticket_priorities."),
				"typeId":     idProperty("Its type, by its id from list_ticket_types."),
				"customerVisible": map[string]any{
					"type": "boolean", "description": "Whether the customer sees the first article; not if not given.",
				},
			}),
			routes: []string{openRoute},
			run: func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
				var args struct {
					Title           string `json:"title"`
					QueueID         uint   `json:"queueId"`
					Body            string `json:"body"`
					ContactID       *uint  `json:"contactId"`
					PriorityID      *uint  `json:"priorityId"`
					TypeID          *uint  `json:"typeId"`
					CustomerVisible *bool  `json:"customerVisible"`
				}

				if refused := decode(raw, &args); refused != nil {
					return nil, refused
				}

				if args.Title == "" || args.QueueID == 0 || args.Body == "" {
					return nil, missing("title, queueId and body")
				}

				return e.call(r, apiCall{route: openRoute, body: present(
					"title", &args.Title, "queueId", &args.QueueID, "body", &args.Body, "contactId", args.ContactID,
					"priorityId", args.PriorityID, "typeId", args.TypeID, "customerVisible", args.CustomerVisible)})
			},
		},
		{
			name:  "write_in_ticket",
			title: "Write in a ticket",
			description: "Writes an article in one ticket: a note for the agents, or - with customerVisible - an " +
				"answer the customer sees. The minutes given are noted as time spent on the ticket.",
			input: object([]string{"id", "body"}, map[string]any{
				"id":      idProperty("The ticket, by its id from list_tickets."),
				"body":    textProperty("What the article says."),
				"subject": textProperty("Its subject, if it needs one."),
				"customerVisible": map[string]any{
					"type": "boolean", "description": "Whether the customer sees it; a note for the agents if not given.",
				},
				"minutes": countProperty("Minutes spent on the ticket, noted with the article.", 0, 0),
			}),
			routes: []string{writeRoute},
			run: func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
				var args struct {
					ID              uint    `json:"id"`
					Body            string  `json:"body"`
					Subject         *string `json:"subject"`
					CustomerVisible *bool   `json:"customerVisible"`
					Minutes         *uint   `json:"minutes"`
				}

				if refused := decode(raw, &args); refused != nil {
					return nil, refused
				}

				if args.ID == 0 {
					return nil, missing("id")
				}

				if args.Body == "" {
					return nil, missing("body")
				}

				return e.call(r, apiCall{
					route:  writeRoute,
					params: map[string]string{"id": number(args.ID)},
					body: present("body", &args.Body, "subject", args.Subject,
						"customerVisible", args.CustomerVisible, "minutes", args.Minutes),
				})
			},
		},
		{
			name:  "change_ticket",
			title: "Change a ticket",
			description: "Changes one ticket by its id: its title, queue, state, priority, type or owner. Only the " +
				"fields given change, and every change is written into the ticket's history as yours.",
			input: object([]string{"id"}, map[string]any{
				"id":           idProperty("The ticket, by its id from list_tickets."),
				"title":        textProperty("What the ticket is now about."),
				"queueId":      idProperty("The queue it moves to, by its id from list_queues."),
				"stateId":      idProperty("Its new state, by its id from list_ticket_states."),
				"priorityId":   idProperty("Its new priority, by its id from list_ticket_priorities."),
				"typeId":       idProperty("Its new type, by its id from list_ticket_types."),
				"ownerId":      idProperty("The agent who owns it from now on, by their id from list_assignees."),
				"pendingUntil": textProperty("The moment a waiting state waits for, as RFC 3339."),
			}),
			idempotent: true,
			routes:     []string{changeRoute},
			run: func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
				var args struct {
					ID           uint    `json:"id"`
					Title        *string `json:"title"`
					QueueID      *uint   `json:"queueId"`
					StateID      *uint   `json:"stateId"`
					PriorityID   *uint   `json:"priorityId"`
					TypeID       *uint   `json:"typeId"`
					OwnerID      *uint   `json:"ownerId"`
					PendingUntil *string `json:"pendingUntil"`
				}

				if refused := decode(raw, &args); refused != nil {
					return nil, refused
				}

				if args.ID == 0 {
					return nil, missing("id")
				}

				return e.call(r, apiCall{
					route:  changeRoute,
					params: map[string]string{"id": number(args.ID)},
					body: present("title", args.Title, "queueId", args.QueueID, "stateId", args.StateID,
						"priorityId", args.PriorityID, "typeId", args.TypeID, "ownerId", args.OwnerID,
						"pendingUntil", args.PendingUntil),
				})
			},
		},
	}
}

// byID is a tool that takes a record's id and calls one route for it.
func byID(route string) func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
	return func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
		var args struct {
			ID uint `json:"id"`
		}

		if refused := decode(raw, &args); refused != nil {
			return nil, refused
		}

		if args.ID == 0 {
			return nil, missing("id")
		}

		return e.call(r, apiCall{route: route, params: map[string]string{"id": number(args.ID)}})
	}
}

// plain is a tool that takes nothing and calls one route.
func plain(route string) func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
	return func(e *endpoint, r *http.Request, raw json.RawMessage) (json.RawMessage, *refusal) {
		var args struct{}

		if refused := decode(raw, &args); refused != nil {
			return nil, refused
		}

		return e.call(r, apiCall{route: route})
	}
}

// routesOf are the routes some tool calls.
func routesOf(offered []tool) []string {
	var routes []string

	for _, t := range offered {
		routes = append(routes, t.routes...)
	}

	return routes
}

// describe is how tools/list names the tools.
func describe(offered []tool) []map[string]any {
	described := make([]map[string]any, 0, len(offered))

	for _, t := range offered {
		described = append(described, map[string]any{
			"name":        t.name,
			"title":       t.title,
			"description": t.description,
			"inputSchema": t.input,
			"annotations": map[string]any{
				"title":           t.title,
				"readOnlyHint":    t.readOnly,
				"destructiveHint": t.destructive,
				"idempotentHint":  t.idempotent || t.readOnly,
				// Nothing reaches past this installation.
				"openWorldHint": false,
			},
		})
	}

	return described
}

// decode reads a tool's arguments, refusing a name the tool does not take and
// a value of the wrong kind in words an assistant can act on.
func decode(raw json.RawMessage, into any) *refusal {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || string(trimmed) == "null" {
		raw = json.RawMessage("{}")
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(into); err != nil {
		return &refusal{status: http.StatusBadRequest, message: "the arguments do not fit the tool: " + err.Error()}
	}

	return nil
}

func missing(what string) *refusal {
	return &refusal{status: http.StatusBadRequest, message: "the tool needs " + what}
}

// queryOf is a query of the pairs whose value is not empty.
func queryOf(pairs ...string) url.Values {
	query := url.Values{}

	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			query.Set(pairs[i], pairs[i+1])
		}
	}

	return query
}

// present is a body of the pairs whose value was given, so a field left out is
// left alone rather than set to nothing.
func present(pairs ...any) map[string]any {
	body := map[string]any{}

	for i := 0; i+1 < len(pairs); i += 2 {
		name, _ := pairs[i].(string)

		switch value := pairs[i+1].(type) {
		case *string:
			if value != nil {
				body[name] = *value
			}
		case *float64:
			if value != nil {
				body[name] = *value
			}
		case *uint:
			if value != nil {
				body[name] = *value
			}
		case *bool:
			if value != nil {
				body[name] = *value
			}
		}
	}

	return body
}

// number writes a count or an id for a query or a path, and nothing for zero,
// which no id is and which every count here means as "not given".
func number(n uint) string {
	if n == 0 {
		return ""
	}

	return strconv.FormatUint(uint64(n), 10)
}

func object(required []string, properties map[string]any) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

func idProperty(description string) map[string]any {
	return map[string]any{"type": "integer", "minimum": 1, "description": description}
}

func textProperty(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func countProperty(description string, minimum, maximum int) map[string]any {
	property := map[string]any{"type": "integer", "minimum": minimum, "description": description}
	if maximum > 0 {
		property["maximum"] = maximum
	}

	return property
}
