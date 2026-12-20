-- Keep the v1 sample and its approval state. Only advance the known Intel build.
UPDATE workload_recipes
SET image_digest = 'sha256:7f101f7531b1a736909b99f5aea07331e176c32ee94d4ddc98e67322d7c707bd'
WHERE name = 'windows-directml-uhd620-linear-v1-test'
  AND image_repository = 'builtin.hyperlooms/windows-directml-uhd620-linear-v1'
  AND execution_backend = 'windows_directml'
  AND image_digest = 'sha256:874011834f4b8cf5e6d758bae4b433aeb16a84d7d996d7f63c4ebb126172e573';
