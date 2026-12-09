-- @setup
CREATE TABLE categories (
    category_id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    category_name TEXT NOT NULL UNIQUE
);

CREATE TABLE source_types (
    type_id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    type_name TEXT NOT NULL UNIQUE
);

CREATE TABLE sources (
    source_id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_name TEXT NOT NULL,
    website TEXT NOT NULL,
    category_id INTEGER NOT NULL REFERENCES categories(category_id),
    type_id INTEGER NOT NULL REFERENCES source_types(type_id)
);

CREATE TABLE materials (
    material_id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id INTEGER NOT NULL REFERENCES sources(source_id),
    title TEXT NOT NULL,
    link TEXT NOT NULL,
    published_on DATE NOT NULL
);

CREATE TABLE notes (
    note_id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    material_id INTEGER NOT NULL REFERENCES materials(material_id),
    note_text TEXT NOT NULL
);

INSERT INTO categories (category_name)
VALUES ('Ecology'), ('Transport'), ('Education');

INSERT INTO source_types (type_name)
VALUES ('Open data portal'), ('Official website'), ('Research archive');

INSERT INTO sources (source_name, website, category_id, type_id)
VALUES
    ('City Open Data', 'https://example.org/city-data', 1, 1),
    ('Public Transit Office', 'https://example.org/transit', 2, 2),
    ('University Archive', 'https://example.org/university', 3, 3),
    ('Parks Department', 'https://example.org/parks', 1, 2);

INSERT INTO materials (source_id, title, link, published_on)
VALUES
    (1, 'Air quality measurements', 'https://example.org/city-data/air', '2025-03-10'),
    (1, 'Water quality report', 'https://example.org/city-data/water', '2025-04-15'),
    (2, 'Bus route map', 'https://example.org/transit/routes', '2025-05-01'),
    (3, 'Education statistics', 'https://example.org/university/statistics', '2025-06-20');

INSERT INTO notes (material_id, note_text)
VALUES
    (1, 'The dataset includes monthly measurements.'),
    (2, 'The report explains the sampling method.'),
    (3, 'The map lists weekday routes.');

-- @list_sources
SELECT s.source_id, s.source_name, c.category_name, t.type_name, s.website
FROM sources AS s
INNER JOIN categories AS c ON c.category_id = s.category_id
INNER JOIN source_types AS t ON t.type_id = s.type_id
ORDER BY s.source_id;

-- @sources_by_category
SELECT s.source_id, s.source_name, s.website
FROM sources AS s
INNER JOIN categories AS c ON c.category_id = s.category_id
WHERE c.category_name = $1
ORDER BY s.source_id;

-- @materials_by_source
SELECT m.material_id, m.title, CAST(m.published_on AS TEXT) AS published_on
FROM materials AS m
WHERE m.source_id = $1
ORDER BY m.material_id;

-- @materials_with_notes
SELECT m.material_id, m.title, n.note_text
FROM materials AS m
LEFT JOIN notes AS n ON n.material_id = m.material_id
ORDER BY m.material_id, n.note_id;

-- @count_materials
SELECT s.source_id, s.source_name, COUNT(m.material_id) AS material_count
FROM sources AS s
LEFT JOIN materials AS m ON m.source_id = s.source_id
GROUP BY s.source_id, s.source_name
ORDER BY s.source_id;

-- @materials_since
SELECT m.material_id, m.title, CAST(m.published_on AS TEXT) AS published_on
FROM materials AS m
WHERE m.published_on >= $1
ORDER BY m.published_on, m.material_id;

-- @add_material
INSERT INTO materials (source_id, title, link, published_on)
VALUES ($1, $2, $3, $4);

-- @rename_material
UPDATE materials
SET title = $2
WHERE material_id = $1;

-- @delete_material
DELETE FROM materials
WHERE material_id = $1;

-- @show_material
SELECT m.material_id, m.title, m.link, CAST(m.published_on AS TEXT) AS published_on,
       s.source_name
FROM materials AS m
INNER JOIN sources AS s ON s.source_id = m.source_id
WHERE m.material_id = $1;

-- @begin
BEGIN;

-- @rollback
ROLLBACK;
