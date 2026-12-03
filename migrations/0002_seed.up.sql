INSERT INTO garages (code, name) VALUES
    ('GAR01', 'Garagem Brasilia'),
    ('GAR02', 'Garagem Cuiaba');

INSERT INTO terminals (code, city, tz) VALUES
    ('BSB', 'Brasilia',    'America/Sao_Paulo'),
    ('GYN', 'Goiania',     'America/Sao_Paulo'),
    ('FOR', 'Fortaleza',   'America/Fortaleza'),
    ('CBA', 'Cuiaba',      'America/Cuiaba'),
    ('PVH', 'Porto Velho', 'America/Porto_Velho'),
    ('MAO', 'Manaus',      'America/Manaus');

INSERT INTO drivers (registration, name, garage_code) VALUES
    ('12345',    'Carlos Almeida', 'GAR01'),
    ('12346',    'Marina Souza',   'GAR01'),
    ('12347',    'Joao Pereira',   'GAR01'),
    ('12348',    'Ana Ribeiro',    'GAR01'),
    ('22345',    'Paulo Mendes',   'GAR02'),
    ('22346',    'Lucia Ferraz',   'GAR02'),
    ('22347',    'Rui Barbosa',    'GAR02'),
    ('22348',    'Telma Castro',   'GAR02');

INSERT INTO vehicles (prefix, garage_code) VALUES
    ('40512', 'GAR01'),
    ('40513', 'GAR01'),
    ('40514', 'GAR01'),
    ('40515', 'GAR01'),
    ('50512', 'GAR02'),
    ('50513', 'GAR02'),
    ('50514', 'GAR02'),
    ('50515', 'GAR02');
