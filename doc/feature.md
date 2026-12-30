# Features

What the application does, and the rules it keeps while doing it.

QubitDesk is still being built. The teams, the tickets and their mail, the
customers they are for, service levels, the automation, the knowledge base, the
customer portal, the inventory of assets and change management are here, and
what follows is what an installation already has.

## What is included

| Area | Implementation |
| --- | --- |
| Storage | SQLite (pure Go, no cgo), PostgreSQL or MySQL - chosen in the installer, never defaulted |
| Concurrency | SQLite runs in write-ahead logging, so a save and a page load do not refuse each other |
| Schema | GoFr migrations, applied automatically at start-up |
| API | REST under `/api/v1`, documented at `/api-docs` |
| Web interface | Embedded via `go:embed`, vanilla JS with no build step |
| Welcome screen | The greeting, which the title on the bar and *Help* in the account's menu lead to from every screen. It starts the guided tour and tells the staff which version is running, with what changed in it where that is a release. Under it stands where help is found: the Android app, the project's page on GitHub for questions and ideas, the manuals in the reader's language where they are written in it, and the keyboard shortcuts - and for whoever administers a tile each for the version, the newest backup and the latest changes. Every tile somebody may read is shown, saying what will fill it where it holds nothing yet, and leads to the card that keeps its figure. The tiles stand where their owner puts them, in an order kept on the account, so the phone shows the arrangement made at the desk. They are arranged after *Customize dashboard* above them is pressed - shown where the pointer or the keyboard is, and always on a touch screen - and until *Done*: dragged by its face with a mouse or by a handle, or moved with the arrow keys on it; a tile somebody does not need is put away with its eye, and while the tiles are arranged it keeps its place under a pale veil, with a closed eye that brings it back |
| Main menu | The places work is done in, down the left side as an icon each: *My tickets* for a customer, *Home*, *Tickets*, *Assets*, *Organisations*, *FAQ* and *Changes*, those the account's roles open. A place says its name beside its icon while it is pointed at or reached from the keyboard, and every place all the time once the arrows at the foot of the menu are pressed, which is kept for the account in that browser |
| A new record from anywhere | The *+* on the bar names what it begins: a record of the place on show - a ticket, an asset, an organisation, an FAQ article, a change - and a ticket at a place that keeps none. The arrow beside it, on a telephone the plus itself, opens the choice of every record the account may make, and brings up its form at the place it is kept at |
| A search from anywhere | The field on the bar looks for words in what the place on show keeps - the tickets, the assets, the organisations, the FAQ, the changes - and in the tickets at a place that keeps nothing to look for. The mark at its start says what it looks through and opens the choice of every kind of record the account may read, contacts among them. What it finds is shown at its place with the words in the search there, and a whole ticket number opens the ticket. Where the bar is short of room it is a magnifier that opens the field |
| Favourites from anywhere | Behind the star on the bar, the searches an agent kept from the ticket list and after them the ones other agents share, each by whose it is, with how many there are. One of them brings up the list with what it finds |
| An address for every screen | A place, what its list is asked for, a ticket, an asset and the forms they are written in each have an address of their own: a reload comes back to it, the browser opens it in a tab beside this one, and sent to a colleague it shows them what their own rights let them see. One that does not open says why - none of the reader's roles has the right to it, what it names is gone, or there is nothing at it - and leads to the nearest place there is |
| Screens in tabs | *Home* is sorted into at a glance and the statistics; *My account* into the profile - its picture, the appearance and the language, and the time zone - notices, sign-in, apps, the API, and privacy and help; *Settings* into general, fields, appearance, sign-in, the directory, operation, data and logs. A tab with nothing on it for an account is not offered, a screen comes back on the tab it was left on, and whatever points at a card - a banner's link, the guided tour - opens its tab |
| Long pages | A page that has been scrolled offers the way back to its top at the foot of the window, at the left for an agent and at the right for a customer; on a telephone it stands above the dock and makes way with it |
| On a telephone | The places used most in a dock at the foot of the screen, where a thumb reaches: those of *My tickets*, *Home*, *Tickets* and *FAQ* the role may open, and *More*, which carries the account's picture, or its initials, with a dot while something new was written in the account's tickets or the account was told something, and opens one sheet above it: the account's name and role at its head, the search, the star, the counters of its tickets, the bell, every other place, and *My account*, *Settings* where the role may open them, *Help* and the way out at its foot. The bar holds the mark, the title and the way to a new record alone. The dock fades out while somebody scrolls the page or presses on it for half a second, stays away while their finger rests on it, and comes back once the page is still and the finger lifted - except for whoever asked their system for less motion. The same in the Android app, which shows the web interface |
| Keyboard shortcuts | `0` to `9` for the start screen and the places in the order the navigation shows them, `N` for the record the bar's *+* names, `/` for a screen's search, or the bar's where it has none, `Ctrl+S` to save the form in hand and `?` for the legend under *My account*'s privacy and help, which lists them for the reader's own places. None acts while somebody types in a field or a window is open; the keys of their own can be switched off there, per account in the browser |
| Profile picture | Chosen on *My account*'s profile as the logo is chosen: a PNG or a JPEG, then the part of it the round on the bar shows, and the preview pressed to choose another part at any time; the choice, like a removal, is kept when the card is saved. The picture is kept for that, written out again at no more than 1,024 pixels so that nothing its camera noted - where it was taken among it - is kept with it, and another part is sent as the part alone. Seen by nobody but its owner; the initials stand in until there is one |
| Access control | RBAC with roles administered at run time; bcrypt password hashes |
| Sign-in | Session cookies, optional passkeys and TOTP two-factor per user, a browser's Kerberos ticket where a keytab and a directory are configured, and an OpenID Connect provider - Keycloak, Authentik, Entra ID, Google - for the accounts their owners linked to it |
| Taking an account out of use | An account is active, deactivated until somebody makes it active again, or locked to the end of a day - kept with the tickets it owns and its name on what it wrote, where deleting it releases the tickets and leaves what it wrote named by a number alone. Out of use it cannot sign in, its sessions and personal tokens stop at once, its password is told how it stands once it has matched, and a directory synchronisation never deletes one an administrator took out of use. An account Active Directory switches off is taken out of use by the next synchronisation and put back once the directory switches it on again. Not the built-in administrator, and not your own account |
| Live log | The process log, filterable and searchable, for whoever administers |
| Administration log | Who created, changed or deleted an account, a role, a team, a state, a priority, a type, a calendar, a service level, a value of the catalog, a class's definition, a field of the installation's own, a text module, a notification, a macro, an execution plan or a job, ran a job, gave a contact the portal or took it away, saved a setting, synchronised the directory, switched maintenance mode, made or downloaded a backup, or updated or restarted the application, kept across restarts and readable under *Settings* by whoever administers - searched by the name of whoever made a change or had it made to them, or by what it was, narrowed to the part of the installation it was made to - the accounts, the roles, the settings, the installation, the directory, the ticket setup, the catalog, the communication or the automation - read newest or oldest first and paged, all over every change it holds |
| Long lists | A table of more than ten rows shows a page at a time - ten, 25, 50 or 100, kept per account in the browser - with a search over its rows, a filter where its rows sort into kinds (an account's roles), sorting by any column heading - days and figures as days and figures, in the reader's own way of writing them - and scrolls inside its card with its headings in view. Ticking rows acts on the page on screen, from a bar that takes the page steps' place at the foot of the table and floats at the foot of the window while the table reaches past it, so ticking moves nothing |
| One like another | An organisation, a contact, an asset or an FAQ article is duplicated from its own screen or from its list, where it is ticked alone or in the menu of its line: the form for a new one opens with what that one says, but for what is that one's alone - a customer number, an address by mail - and what is no longer offered, to be changed and kept as a record of its own |
| Several records at once | Organisations, contacts, assets and FAQ articles ticked in one of their lists are changed together, on a screen of its own behind *Bulk action*: a line for each property says what it is changed to, that it is cleared, or what is added to what each says of its own - another organisation to a contact's, a line under a comment, one more of several choices, another keyword of an article - over the list of those it is done to, any of which can still be left out. What tells one from another, a contact's name or a number, is not offered, nor is what an article says. Assets are changed in their name, their states and whatever the classes of those chosen ask for alike, each into its next version, and are linked with tickets, other assets and changes in the same run. Each record is changed as it would be alone: a refusal holds up none of the others, is shown with its reason, and leaves what it refused ticked, to be run again once that is put right. The screen has an address, which can be reloaded or sent to a colleague |
| Lists as files | The lists of the tickets, the assets, the FAQ articles, the organisations and the contacts, and what happened to a ticket or an asset, are saved as a CSV file at a press: every row the list finds, on whatever page it stands, in the list's order and as its search and its filter narrow it, or the rows that are ticked alone, from the bar under the table. The file has the list's columns in the reader's language, says a ticket's team and an article's category with those they stand under, and is written for a spreadsheet of the reader's region: its values are parted by the sign that region opens a file with, a moment comes in as a moment, and what a spreadsheet would take for a formula or a figure - a customer's subject that begins with an equals sign, a post code with a zero in front - stays the text it is |
| Windows | Creating and correcting an account or a role, a new token's value and the second factor's setup open in a window over the screen - creating from a *+ New ...* button on the card that lists the records. The window's own way out, Escape or a press beside it closes it; a press beside it not once something has been typed, which it would throw away. A role nothing can change closes with *Done* |
| Backups | The whole installation in one file sealed with `BACKUP_PASSPHRASE`, made under *Settings* now and downloaded, or on a schedule and kept on the server, the oldest going past the number set; restored through the installer into an empty database of any of the three dialects |
| A way back in | `qubitdesk-web recover` on the server gives the built-in administrator a one-time password and takes its second factor off; an administrator removes a lost second factor from anybody else's account |
| Tickets | Under *Tickets*, the tickets of the teams the reader's roles reach. Beside the list stand the teams as a tree whose branches fold away, one by one or all at once, each team with how many of its tickets still to do are free and how many there are, and the searches kept from it, in a column that is put away and brought back at a press; over it a search by a number, by words from titles and articles and by the addresses those came from and went to, an asterisk in a word standing for anything, finished tickets included, which looks in the team that is chosen or, at a press, in every one, and by more criteria. It opens on the reader's own teams, the newest ticket first, sorts by any column in the reader's language, and each line says what is unread, watched and locked, a finished ticket standing paler than the rest; an arrow at its end folds out under it who wrote the ticket's first article and what that says, without opening the ticket or marking anything read. What the list shows - a team or a search, with its filter and its order - stands in its address and in what the browser's tab is called, so a reload brings the same list back and it can be kept or sent to a colleague, who is shown what their own rights let them see. The bar counts the tickets the reader works on, watches and holds locked, whatever screen is shown, and in how many of them something new was written; each number opens its tickets. A ticket is opened with a title, its team, what was said and the files that go with it, and starts new, normal and unclassified unless told otherwise, owed what its team's SLA promises and marked overdue in the list once a promise has passed unkept; opened from the list by a press on its line it has a screen of its own, whose address can be reloaded, opened in another tab or sent to a colleague: its name and what can be done with it, which stay in view while it is read, a tab each for what it is - in groups, naming nothing it does not have - for what it is linked with, for what happened to it and for its files, each with the way to its article, and under them how the promises of its SLA stand - running, about to run out, suspended, fulfilled or violated, said in words and in the colour of the worst of them while the card is folded, and opened with the moments of each and how far off they are - and what was written in it: each article a card under its number and its subject, which says whom it is by, how and when it came, whether the customer sees it, that a mail did not go out, how many files came with it and the time noted with it. The first is open and the rest are folded to their headings, and an article counts as read once its card is opened, or every one of them at one press. They are narrowed by words, a name or a file, by the side they came from, to what the customer sees, to what is unread and by the days they were written on, and are read the oldest or the newest first. Beside it stand whom it is for and how they are reached, with the way to every open ticket of theirs and of their organisation, the assets that name either, what else is open for them, and the articles of the knowledge base about what its title and its subject say, each read over the ticket and put into the answer at a press - each card for whoever may read what it says, and the column put away and brought back at a press. The ticket with everything written in it, or one of its articles alone, is printed at a press: a PDF with the pictures of its texts, in the reader's language, on the paper and of no more pages than the installation says. A ticket takes a note or a call with the minutes worked and the files that come with it - at most 20 MB each, each with the sign of its kind, a picture looked at over the page among the others of its article and a PDF in a window of its own, and saved again under the names they came with, one by one or several at once as an archive, all of an article's or those that are ticked in the list - is corrected in the form that opened it, which *+ Ticket* on the bar brings up from every screen and which keeps what was begun in it, locked - which makes whoever locks a ticket nobody owns its owner, and a new one open, and an owner given by hand its responsible agent too while it has none, which a move to another team releases unless the installation says otherwise, and which frees itself once it has run as long as the team allows, counted from the lock or from the last answer the customer saw in the installation's working hours where it names a calendar of its own - set to wait for a moment, after which a ticket in a state that moves on by itself goes to the state that state names - closed for the one that ships - and loses its lock where that closes it, watched, and tells what happened to it by the names things had then. A ticket of a team the role only reads is shown and not offered for change, and one of a team the role does not reach is not there at all |
| Customers | Under *Organisations*, the organisations tickets come from and the people at them, found by one search over any word of who they are, how they are reached and where they are. Each is a list a page at a time, sorted by every heading and narrowed by a filter of its own; a switch leaves the contacts of the organisations listed alone, or of those that are ticked, and the address of the screen says all of it, so that what was found can be sent to a colleague. Either has a screen of its own, opened by a press on its line, whose address can be reloaded, opened in another tab or sent to a colleague. An organisation says its number where it has one, what kind it is, its website, where it is and the mail domains it is recognised by, so that a contact added at one of them belongs to it, and below that lists its contacts, its assets and its tickets still to do; a contact says how they are reached, where they sign in, and below that the organisations they belong to, their assets and their tickets. Beside each contact and each organisation in those lists stands how many of its tickets are new, are open and wait for a reminder, and each of the three leads to the tickets it counts. From an organisation a contact is added to it, from a contact a ticket is opened for them, and either is corrected, made from a copy of another, or deleted there. Their forms have screens of their own, where what was begun outlasts a reload and where whoever sends one is asked before what a colleague changed in the meantime is taken back. Seen by whoever holds *See customers* and changed by whoever holds *Create and change customers*, whichever team a ticket for them landed in. A ticket is for a contact, found by typing in the form that opens it, and for the contact's organisation unless corrected, and it names both; from there, and from every asset naming one, a press leads to their screen. An organisation contacts or tickets belong to is made invalid rather than deleted; deleting a contact tickets are for asks a second time, saying how many, and keeps the tickets, for nobody. Whoever changes customers gives a contact access to the customer portal on the contact's screen: an account under the contact's name and address, which reaches the portal and nothing else, with a password for one sign-in - a new one is given the same way and ends the sessions the account had open. The account follows the contact's name and address and goes with the contact, or when the access is taken away; whether the contact sees their organisation's tickets in the portal as well as their own is a switch on the contact, off unless somebody turns it on. An account a contact signs in with is given no role that administers the installation, whichever way it would get there |
| Settings | Everything that sets the installation up is behind *Settings* in the account's menu rather than in the menu at the left, which keeps to the places work is done in: the system, the accounts, the roles, the ticket setup, the communication, the automation, what the assets are set up with and the categories of the FAQ, each an area of its own, shown to whoever holds its right |
| Dashboard | On *Home*, each agent's own widgets: what a saved search finds - theirs, or one another agent shares - as a count, the first tickets, or a chart by team, state, priority, type, owner or responsible agent whose bars open the list searched for them. A widget is asked again the moment a ticket changes, and every half minute to quarter hour as well where it says so, and always shows what its agent may see. A search is shared from the ticket list, with every agent, and each runs it as themselves. Whoever sets the roles up offers the dashboard they arranged to a role, and its agents start with it until they make it theirs by changing it, or go back to it |
| Ticket setup | The teams tickets are sorted to - a tree, each with the roles that reach it to read its tickets or to work in it, and nobody else, saying whether customers open tickets in it from the portal, as the shipped Service Desk does, and what an answer to a closed ticket does: open it again, locked for its previous owner where the team says so, start a new ticket or be refused - and the states, priorities and types tickets are sorted by, a waiting state with the state it moves a ticket on to, the service levels a ticket is owed - minutes until the first answer, between answers - counted from the last answer the customer saw, or from the first of what they wrote since, and owed by nobody while a ticket waits or is finished - and until the solution, counted in the level's calendar, in the installation's where it names none, or around the clock, and the share of each promise's time after which it warns that the promise is about to run out - the calendars their minutes are counted in - the hours of each weekday with their breaks, less the public holidays of a place and free days of its own, once or every year - and the state types a team's unlock time frees a lock in, new and open always among them - administered under *Ticket setup* by whoever holds *Set up teams*. Shipped with QubitDesk's values - seven states, one of each type, five priorities and three types - named in the reader's language; an installation adds its own, and retires a value tickets carry rather than deleting it. What the application moves tickets into by itself - the states new, open, closed and merged, the priority normal, the type unclassified - stays as it shipped but for its icon |
| Icons | Teams, states, priorities, types, the values of the general catalog and the categories of the knowledge base each have an icon before their name, wherever a ticket, an item, a change or an article is listed or opened, and in the portal as well; a ticket's state is a badge in its icon's colour. It is chosen in the entry's form: one of QubitDesk's drawings, in one of eight colours or in that of the words beside it, or a picture of the installation's own. What ships has one already |
| Text modules | Under *Communication*, for whoever holds *Set up text modules*: the texts an article is started from, each offered in its team or in every team and filled for the ticket it is started in, with a comment for whoever keeps them. A salutation in English and one in German ship, greeting the ticket's contact by name, and an example made invalid |
| Formatted texts | Whatever is written to be read is written as it will look: an article of a ticket, a customer's request and answer in the portal, a text module, a team's signature, receipt and rejection, what a notification says, an article of the knowledge base, and what a macro's step writes. Headings, captions, bold, italic and underlined words, colours and highlights, lists within lists, quotes, links, tables, listings and dividing lines stand on a toolbar over the text, which on a telephone keeps the rarer ones behind a ⋯; the usual keys work as well, `-` or `1.` and a space begin a list, and *Edit the HTML* shows the same text as its markup. What is pasted, and what arrives by mail, keeps the formatting QubitDesk knows and nothing else: no font, no script, and for a picture at an address its words alone, because whoever owns the address would learn who reads the text. Into an article - an agent's or a customer's, of a new ticket or a later one - pictures are put with a tool, pasted or let go over the text. Each has a menu where it is pressed: how wide it is, whether the words go on beside it, a caption, and what it says to whoever cannot see it; and any other file brought to the text is attached beside it. The pictures of a mail stand in its text where their sender put them. Pressed in an article that is read, a picture is enlarged, and what is sent or forwarded by mail takes its pictures along. The words are kept beside the formatting, so that a search finds them, a mail carries both, and a program that knows nothing of markup reads the same text |
| Customer portal | For a contact given access, under *My tickets*: the tickets opened for them, the newest first, each with its number, its title, when it was opened, its state and its priority - sorted by any heading, searched by a number or by the words of a title and of whatever the customer is shown in a ticket, and narrowed by two switches that stay as they were left: only their own tickets, or their organisation's as well where the contact is said to see them, and only the open ones, or the finished ones with them. Each opens on a screen and an address of its own, which says where it stands and whom it is for, and under it what was written in it: every article with its files, looked at or saved one by one or all at once, how and when it came and whose words it is - the customer's own, a colleague's by name, or the service desk's without naming anybody. An article folds to its heading; all of them are narrowed by words, a name or a file, by the days they were written on and to the customer's own, and are read the oldest or the newest first. A ticket is answered below them, with files, and where it takes no answer it says so, and leads on to the ticket it was merged into; and a ticket is opened there, in the team the portal offers or, where it offers several, the one chosen. An answer opens a waiting ticket again, and a finished one as its team says - opened again, refused, or a new ticket for the answer. The fields of the installation's own said to be the customer's are shown with it. Nothing of how the service desk works a ticket - its team, its owner, its lock or what it is owed - and no internal note or its files are shown there, nor a field kept from the customer |
| Knowledge base | Under *FAQ*: articles filed in a tree of categories, each saying who may read it - the staff alone, customers signed in as well, or anybody - and for the staff unless told otherwise. The tree stands beside the list, in a column that is put away and brought back at a press, its branches folding away one by one or all at once, each category with how many articles it and those below it hold: a press on one lists them, and a number or words are looked for in the category that is chosen or in every one, wherever they stand in an article's number, title, keywords or text. The list opens on every article that is offered, the one changed last first, sorts by every heading, and what it shows has an address of its own that can be reloaded or sent. An article has a screen of its own, opened by a press on its line, whose address can be reloaded, opened in another tab or sent to a colleague: its number, what it is filed under, who may read it, its language and its keywords, when it was written, who changed it last and when, and what it says. Whoever holds *Write the knowledge base* writes and corrects articles, in a form on a screen of its own where what was begun outlasts a reload and where they are asked before what a colleague changed in the meantime is taken back, and alone sees one made invalid; the categories are kept under *Settings* by whoever holds *Keep the FAQ categories*, and one holding articles is made invalid rather than deleted; one ships, *Misc*. Outside the staff it is read, never what is retired: a customer finds in the portal what is meant for customers and what is public, and anybody finds what is public from the sign-in screen, which offers it only where something is - each searching by words and by category, shown only the categories that hold something they may read |
| General catalog | Under *Settings*, among the assets, for whoever holds *Set up the general catalog*: QubitDesk's lists the assets pick from - their classes, the deployment and incident states with what each means to the code, and lists of the installation's own begun by adding their first value. Shipped values are named in the reader's words; a value nobody should pick any more is retired from its row, never deleted |
| Asset classes | Under *Settings*, beside the general catalog: what an asset of each class holds, written as sections, texts, dates, a value of the catalog, another asset, a contact or an organisation, each with how often it occurs and attributes of its own - and checked whole on the server. A change is kept as a new version beside the ones before it, so an asset stays readable the way it was written; the shipped classes start with QubitDesk's definitions |
| Assets | Under *Assets*, the organisation's inventory: every asset of a class holds what the class's definition says it holds, checked whole on the server before it is kept. A change is kept as the asset's next version, written under the definition its class has then, so what the asset said before stays readable as it was written; what has been retired or deleted since, or is out of its writer's sight, stays where an asset already names it and is not chosen anew. The list opens on what somebody has to see to, the assets in use that have a warning or an incident, with every class beside it by its icon and how many assets in use it holds, in a column that is put away and brought back at a press: a press on a class lists them, words are looked for in the class that is chosen or in every one, among the assets past their use as well, three charts over the list count what is in use or what a search found - how many of each class, in which deployment states, and which of them have a warning or an incident - and list what a bar counts at a press on it, put away and brought back beside the search, every heading sorts, the arrow at a line's end folds out what the asset says, and what the list shows has an address of its own that can be reloaded or sent. An asset has a screen of its own, opened by a press on its line, whose address can be reloaded, opened in another tab or sent to a colleague: its class, its name and its states, who made and changed it, what it is linked with, what happened to it - every change of its name, its states and its attributes, from what to what, each leading to the version it came with, and all of them as a CSV file - and its versions, each folding out what it said, section by section. It is added of a class chosen beside the form, changed, or made from a copy of another, in a form that asks for what the class asks for: a field that may occur more than once is added and taken away at a press, as is one that may be left out, a contact, an organisation or another asset is looked for by a name or a number, and what was begun outlasts a reload. Whoever saves a change to an asset somebody else has changed in the meantime is asked before theirs is taken back. Going from one class to another keeps what both ask for alike. Seen by whoever holds *See the assets* and written by whoever holds *Create and change assets*, in the classes their roles reach and whatever team a ticket about one landed in |
| Changes | Under *Changes*, change management: a change moves on only as its states allow, is ranked by its category and impact unless it is given a priority, and is carried out in work orders, each moving along a state machine of its own. The change is planned, begun and ended by its work orders; whoever a work order is given to reports on it - what was done, its state, when it ran and how long it took - without the right to work on changes, because whoever carries a step out is seldom whoever plans the change. Seen by whoever holds *See the changes* and worked on by whoever holds *Create, move and change changes* |
| Links | A ticket, an asset and a change are linked - the same from both ends, a parent and its child, or one depending on the other - and two records are joined once, whichever way round. A link is made from a record its maker may change to one they may read. A record's screen lists what it is linked with - which kind of record, its number and its name, which opens it, and what it is to this one, *Child* or *Required for* for example - and leaves out every end its reader may not see, and a ticket that was merged into another or removed |
| Automation | Under *Automation*, for whoever holds *Set up the automation*: macros - runs of QubitDesk's ticket steps, from setting the state or a field of the installation's own to deleting the ticket, put together a step at a time and each checked as it is saved - execution plans that start jobs at times of day on the weekdays they name, in the installation's timezone, or when something happens to a ticket, and jobs that run their macros on the tickets their filter takes when a plan says so or when somebody runs one there. A filter is put together a condition at a time - a ticket's team, state or state type, priority, type, owner, responsible agent, service level, the way it came in, its lock, words in its title, whether it is overdue, or a field of the installation's own - in groups, a ticket being taken where every condition of any one group holds, and a notification says which tickets it is about the same way; every such form can be written as the JSON it sends as well. A job acts as the application, so every step meets the rules a person's change meets and goes into the ticket's history as the system's; a step it could not take leaves the ticket where it stood and is shown with its reason in the reader's words, and every run is kept for thirty days |
| System configuration | Under *Settings*, how the installation behaves, option by option, each under the name QubitDesk gives it and with its default - the word a ticket's number is written after and what stands between them, whether moving a ticket to another team releases its lock, and where the manuals are that the help leads to, an address for each language - changed by whoever holds *Administer the installation* and put back to its default with one press. Only what was changed is kept, so an option nobody touched follows a new default after an update |
| Fields of your own | Under *Settings*, the fields an installation adds to its tickets, contacts and organisations - a line or several of text, one or any of a list, a date, a moment or a box to tick - each under a name given once for good, which filters, macros and the API know it by, and shown under the words given it. A field of tickets is filled in where a ticket is opened and corrected, written into the ticket's history in those words, shown in its detail, asked by a job's or a notification's filter in the words its list's values were given, set by a macro's step, and written into a notification or a text module where it names the field; a value is checked against its field on the server, a field no longer offered stays where a ticket holds it, and one tickets hold a value of is made invalid rather than deleted |
| Version | The running build in the footer of every page |
| API access | Personal tokens, scoped by the owner's current role |
| AI assistants | `/api/v1/mcp` speaks the Model Context Protocol: an assistant holding its user's personal token lists the teams and the tickets they reach, counts them, reads a ticket and what was written in it, searches the knowledge base, looks up the states, priorities and types a ticket can have, the agents it may be given to and the customer it is for, opens a ticket, writes in one and changes one - each tool a call of the API route it stands for, made as the token's owner, so it is refused wherever the API would refuse that owner. Deleting a ticket is not among them |
| Android app | The installation's own web interface in an app, so everything the browser does in the same design, connected by scanning the code a new token is shown with, which signs it in; released with every version as `qubitdesk-mobile_<version>.apk`, signed with one key so each release installs over the last - and offered by the app itself: at every start it asks the installation which app fits it - the newest release's once that app speaks a contract the installation serves, even before the installation is updated, its own release's otherwise - and downloads and installs it at a press once it is newer. From Android 12 on the update needs no confirmation, and a notification opens the app again; below, Android asks to confirm. An app and an installation that do not serve each other's contract do not connect, and say which one to update |
| Notifications | Set up under *Communication* by whoever holds *Set up communication* - the twelve a help desk's agents are usually told from their first day with one press, named in the language of whoever pressed: the ticket events one is sent on - among them a reminder that has come, told when the moment a ticket waits for in a pending-reminder state comes and once a day after while it still waits, a lock that ran out, told apart from one somebody released, and a promise of its service level about to run out or run out unkept - the tickets it is about, the articles where it names any - by whom, on which way, seen by the customer or not, so that a customer's answer is told apart from an internal note, and who is told - the owner, the responsible agent, those watching the ticket, those who chose its team, those who work in or read it - with a subject and a text per language, QubitDesk's placeholders filled in each agent's words, once a day at most where it says so. Nobody is told about their own change, the built-in administrator never, and nobody about a ticket they cannot read; a job's change is news like a person's. Each agent finds the latest they were told behind the bell on the bar, which counts what is unread, and all of it under *My account*, and reads it by opening the ticket; the bell turns red for an answer by mail that was not sent, names it to whoever wrote it and to the ticket's owner until they have read it, and leads to it, and for what broke on the page - a server that failed, could not be reached or did not answer in time - which it keeps until somebody takes it off. Under *My account* they switch off the notifications that let them - whole, or by mail alone where they go by mail - and choose the teams they follow; pushing it to a browser is switched on under *Settings*, off as shipped, and each person lets a browser have it under *My account*, where it arrives even with no page open and one that arrives late is shown only while still unread |
| Mail | Under *Communication*, for whoever holds *Set up communication*. Mailboxes are read every minute over IMAP: a message opens a ticket in the team the system address it was written to takes mail into, or else in its mailbox's, or lands in the ticket it answers, found by the message it replies to or the number behind `Ticket#` in its subject. A mailbox, and the outgoing server, at a provider that takes no password - Microsoft 365, or Google without an app password - sign in through a sign-in profile instead, set up from a preset for either and signed in at the provider once, after which the installation gets its own access. A sender nobody knew becomes a contact, at the organisation whose mail domains take the address. Mail filters decide on a message before anything of it is written - ignore it, or choose its ticket's team, state, priority, type, owner, contact, organisation and service level - and what could not be taken in stays flagged in the mailbox and is read again on request. Answers and forwards go out by mail through one outgoing server, from the system address the team sends from - the installation's own addresses, each with the name a customer sees beside it and the team its mail goes into, several teams sharing one where they answer as one - signed with the team's signature and carrying their files; a customer whose message opens a ticket is sent the team's receipt, and one answering a finished ticket its rejection - never a program, and never more than forty automatic messages a day to one address. Notifications go out by mail as well where they say so, and what the server does not take for now - while it cannot be reached or signed in to, or says that it may take it later - is tried again after a minute, five, fifteen, an hour, four and twelve; an answer it turns away for good says why in its ticket, and is unread there again to everybody |
| Public holidays | The public holidays of seventeen countries - Austria, Belgium, Czechia, Denmark, Finland, France, Germany, Ireland, Italy, Luxembourg, the Netherlands, Norway, Poland, Portugal, Sweden, the United Kingdom and the United States - worked out in the binary rather than fetched from anywhere. A country is chosen first, Germany standing ready, and a second picker follows where its holidays differ: a German state or a British nation always, and Alsace, Moselle, South Tyrol, the Azores or Madeira where they keep a day or two more than the rest of their country. The installation chooses under *Settings*. A holiday a country moves off a weekend is kept on the weekday it moves to, and said to be. A service level's calendar keeps them free: the holidays of the place it names, or the installation's where it names none |
| Everything about me | Everything the installation keeps about your account, as a ZIP with a JSON file per part - exactly what erasing it would delete or release, without the hashes, seeds and keys - from *My account*, for anybody signed in |
| Transport | Optional HTTPS with automatic Let's Encrypt certificates |
| Installable | A manifest and icons per installation - its own name, and QubitDesk's mark - so the page installs as an app on a telephone or a desktop, with a shortcut to *My account*. Browsers offer this over HTTPS or on localhost only. *My account* shows the installation's address beside the offer, as text and as a QR code, to open it on a telephone by scanning it rather than typing it |
| Offline | The installed application opens without a network from the shell it kept, and says the installation cannot be reached rather than showing a dead page. Nothing the installation answers is ever shown from a copy. Over HTTPS or on localhost only, like installing |
| Operations | Health and liveness endpoints, Prometheus metrics, tracing (all from GoFr), administered under *Settings* |

## Timezones

An administrator sets one **instance-wide** zone under *Settings*; an
individual can override it under *My account*. An empty personal setting means
"follow the instance", which is the normal case — that way changing the
instance zone moves everyone who has not deliberately opted out.

This is not a display detail. The zone decides which **calendar day** a moment
falls on, which is the day a ticket's number is taken from and the day a service
level's hours are counted in. Zones are validated when saved, because a
plausible but wrong name like `Europe/Munich` would otherwise be stored and then
fall back to UTC at every use, with nothing on screen to show it.

The tz database is compiled into the binary (`time/tzdata`), so zones resolve
identically on a scratch or distroless container with no zoneinfo files of its
own.

## Everything about you

Under **My account**, *Everything about me* downloads what this installation
keeps about your account as a ZIP: a JSON file per part - the account, the
tickets you own or are responsible for, the contact you sign in as, the tickets
you watch, your notifications and the teams you are told about, the articles
you wrote and the time you noted on tickets, your picture with the one its part
is cut from, and the personal tokens, passkeys, sessions, push subscriptions and
provider links you have - each an array of rows with the columns as they are
stored, and `about.json` saying what the archive is. It is the right of access
and of portability (GDPR articles 15 and 20), open to anybody signed in whatever
their roles let them do here, and only ever about their own account.

It holds exactly what erasing the account would delete or release, read from the
same list of tables, so nothing can be erased that could not have been handed
over first - and with it the articles and the time, which erasing leaves in the
tickets because they are the organisation's record. An article is handed over as
where and when it was written rather than as its text: an answer quotes the
customer it answers, and the export of one person is not the place for another's
words. What it leaves out is what would be a way in for whoever finds the file:
the password's hash, the second factor's seed, the hashes of tokens and
sessions, and a passkey's key material. About those it says that they exist,
when they were made and when they were last used.

## Spreadsheets

The accounts and the roles go out and come back as a real **.xlsx** workbook,
from the foot of the card that lists them: accounts with their roles and whether
the password lives in the directory; roles with a column per permission holding
yes or no. Names rather than identifiers, because a column of ids is not
something anybody can fill in by hand.

A column per right rather than one cell listing them, which is what makes the
roles sheet honest. A list in a cell reads well and imports badly: a typo in
`tickets:read, tickets:wrote` is a right silently dropped, and nothing about
it looks wrong until somebody cannot open a screen. A column is a question with
two answers, and a heading naming a right this application does not enforce is
refused by that name — which also catches a file exported from a different
installation. A file may leave rights out; a column somebody deleted is simply
a right the import does not touch.

Two tables deliberately have no sheet. A token's secret exists once, at the
moment it is created, and is not in the database to export. A passkey is bound
to the device holding it and means nothing anywhere else.

The column headings are written in the language the export was asked for, and a file
exported in any of them imports again: the heading row is skipped by position, and
translated values are recognised in every language.

Not comma-separated text. A CSV is what Excel mangles: the separator depends on the
machine's locale, dates are re-interpreted on opening, and a cell containing a
semicolon quietly becomes two columns — none of it recoverable once somebody has
saved over the file. The lists that are saved as CSV are saved to be read, and nothing
reads one back.

The export opens a small menu when pressed: *Everything*, every account or role
there is, or *Current page*, the rows the table is showing - asked for by the
maintainer on 2026-11-30, because the page somebody has narrowed and is looking
at is as often what they want to hand on as the whole of it. A file of a page is
one an import reads back.

The import is **two steps, and writes what is ticked**:

1. *Check the data* reads the file and opens a window over the screen showing every
   row — what writing it would do, or why it cannot be written, named by its line in
   the sheet so you know where to look. It writes nothing; closing the window leaves
   the file chosen for a second look.
2. *Import*, in that window, writes the rows that are ticked.

Every row says what writing it would do, in a colour of its own on the row's edge and
on a mark in its last cell, and a line over the table counts each kind. A role is
*new* (green), *changes* something (blue), or is *unchanged* (grey); an account
*changes* something or is *unchanged*, because an import never creates one. The
rows that would do something start ticked. An unchanged row is shown and cannot be
ticked, so importing the same file a second time writes nothing twice. A refused
row (red) cannot be ticked either - decided by the maintainer on 2026-11-30.

A file can say the same thing twice. A role or an account is matched by its name
or its address, so a row naming what an earlier row of the file names is refused
and says which row named it first - written, it would have been an account
written over twice, or an import stopped half-way on a role's name being taken.

A file half-imported leaves nobody able to say which half, or which rows came
from it. That is why what is written is what was on screen with a tick, and why an
import through the API that names no rows to leave out — the `skip` field — still
refuses the whole file for a single refused row. Every row goes through the rules
the API enforces — by calling them, not by restating them.

Accounts are matched on the mail address and are **changed**, not created: a new
account needs a password, and a password that arrives in a spreadsheet is a password
that gets mailed around. Roles are matched on the name and are both — everything a
role is fits in a row, so a file can describe one that does not exist yet without
carrying anything that has no business being in a spreadsheet. The roles the
application ships with are the exception the role editor already makes: neither
their rights nor their description can be changed from a cell any more than from
the screen.

Why a row was refused is written in the reader's language, like the headings above it
and the values in it. The reasons are a fixed set, so each one travels as a code with
whatever its sentence names — the row number, the offending word — rather than as a
sentence assembled on the server in English.

## The logo, and where it is drawn

**The logo stands at the left of the bar once somebody has signed in, and
nowhere else.** The browser tab, the sign-in screen and the installed app's icons
show QubitDesk's own mark whatever is uploaded — decided on 2026-11-18, because
those places say which program this is, before anybody has signed in to the
installation that runs it.

A logo is a **PNG or a JPEG**, up to 256 KB. Not an SVG: the bar draws a copy cut
to the part chosen for it, and the cut is made on the server, from pixels — a
drawing would be stored and never cut.

**It is converted when it is saved**, into a copy the bar draws: at most 656×192,
for the 328×48 the bar gives it - at least twice the drawn size, because a screen at
twice the density draws twice as many pixels for the same box. Derived once and
stored, so a page load reads it rather than making it, and a restart has nothing
to redo. It also shrinks what every visitor downloads: the branding answer carries
the copy rather than the original. A 440×80 copy is made beside it as well,
because the API has always sent one as `logoHeader`.

**Which part of the logo the bar uses is yours to choose.** Press the preview on
the appearance screen and drag: any part, in any shape, from any corner. The
selection opens on the shape of that copy, because that is the one selection
nothing has to be done to, but nothing holds it there — and a part that is not
that shape is fitted into the room rather than stretched to fill it. A wordmark
with a symbol at one end can read better as the symbol alone. Nothing has to be
chosen: a logo starts as all of itself, which is what most installations will
leave it as.

The choice is remembered per logo. Uploading a different logo forgets it, because
a selection made against one picture means nothing against another.

**Until a logo is configured, the bar shows a chip with QubitDesk's Q.** That slot
belongs to whoever runs the installation, and filling it with our mark would make
an unbranded installation look branded by somebody else, so the chip only stands
in for a logo. The application's own mark — QubitDesk's Q and D in white on a
blue tile, the right of the Q's ring the stem of the D, the Q's tail coming to a
point beneath them and a ticket in its counter — has its own places: the
browser tab, the sign-in card, the installer, the installed app's icons, the
`.exe`, the Android app, and the button beside the title that leads to the
welcome screen. It is drawn (`internal/interface/web/asset/favicon.svg`) rather
than a font character.
`go run ./build/icon > build/icon.ico` and
`go run ./build/icon -favicon > internal/interface/web/asset/favicon.ico` redraw
the two icon files from the same geometry whenever it changes, and tests fail
until they have.

**Every installation is called QubitDesk, and the title is added to that
name.** It follows after a bar, as in *QubitDesk | htp.net*. The full name
appears in the header, on the sign-in card, in an authenticator app and on a
passkey prompt. With nothing written, the name is *QubitDesk* alone.
`APP_NAME` names none of these; it is the name the framework records traces
under.

**The tab can add something shorter of its own**, under *Browser tab* beside the
title. The two additions are one until the header's is too long for a tab: a
browser cuts a tab off after a couple of dozen characters, and somebody has six
of them open — "QubitDesk | Beispiel GmbH & Co. KG" reads as
"QubitDesk | Beispie…" in every one. Left empty, the tab adds what the
header adds. It translates like the other texts.

**A language you have written nothing for follows the base.** The form fills each language
with the base text so you can see what a reader of it currently gets; leaving
that untouched means exactly what it looks like — nothing written here. Rename
the installation later and every untranslated language follows along.

Saving redraws the bar where it stands, without reloading the page, so you stay
where you were on the screen.

## Business rules

The server enforces these; the interface merely also hides what is not allowed:

- Email addresses are unique.
- The built-in administrator cannot be deleted, and keeps a role that can still
  administer.
- *Superuser*, *System Admin*, *Agent User* and *Customer* cannot be deleted,
  renamed or changed — not their rights or how far they reach, in either direction,
  and not their description. *Superuser* is the system role on top of that, the one
  that always administers. Every other role that ships is the installation's.
- A role has to grant at least one permission. One that grants nothing can be assigned,
  and whoever holds it signs in to an interface with nothing on it, which reads as a
  broken installation rather than as a decision.
- A role still assigned to someone cannot be deleted.
- The role the directory hands to every account it brings in cannot be one that
  administers the installation.
- Deleting an account that owns unfinished tickets has to be confirmed, and the
  refusal says how many. The tickets stay, without an owner.
- An account the directory keeps cannot be renamed, readdressed or deleted here; the
  directory decides who it is, and only its roles are this installation's to choose.
