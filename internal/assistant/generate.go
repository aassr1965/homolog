package assistant

// Régénère la base de connaissances fonctionnelle embarquée (catalogue UI, règles
// métier/RBAC et procédures OQ/PQ sanitisées). À relancer après toute évolution
// de web/index.html, internal/domain ou du protocole de qualification.
//
//go:generate go run ../../cmd/gen-assistant-kb
