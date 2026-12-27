CREATE TABLE teams (id int PRIMARY KEY, name text NOT NULL);

CREATE TABLE members (
  team_id int NOT NULL REFERENCES teams (id),
  name text NOT NULL,
  role text NOT NULL,
  PRIMARY KEY (team_id, name)
);

INSERT INTO teams VALUES (1, 'Demo team');
INSERT INTO members VALUES (1, 'Ana', 'owner'), (1, 'Ben', 'owner'), (1, 'Cleo', 'viewer');
