DELETE FROM vehicles  WHERE garage_code IN ('GAR01', 'GAR02');
DELETE FROM drivers   WHERE garage_code IN ('GAR01', 'GAR02');
DELETE FROM terminals WHERE code IN ('BSB', 'GYN', 'FOR', 'CBA', 'PVH', 'MAO');
DELETE FROM garages   WHERE code IN ('GAR01', 'GAR02');
