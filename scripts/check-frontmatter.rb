# frozen_string_literal: true

# Use the YAML parser in Ruby's standard library. Line-oriented extraction can
# accept invalid YAML or report a different description from the one agents see.
require 'yaml'

EXPLICIT = %w[go-architecture go-plan go-project].freeze
FIELDS = %w[name description license metadata disable-model-invocation].freeze

def mapping(source)
  stream = YAML.parse_stream(source)
  raise 'expected one YAML document' unless stream.children.length == 1

  stream.each do |node|
    next unless node.mapping?

    keys = node.children.each_slice(2).map { |key, _| key.value }
    repeated = keys.group_by(&:itself).find { |_, values| values.size > 1 }
    raise "remove duplicate key #{repeated.first}" if repeated
  end
  value = YAML.safe_load(source)
  raise 'expected a YAML mapping' unless value.is_a?(Hash)

  value
end

def check_description(source, description, explicit)
  raise 'write a non-empty description' unless description.is_a?(String) && !description.strip.empty?
  unless source.lines.any? { |line| line.chomp == "description: #{description}" } && !description.include?("\n")
    raise "write description on one plain line without YAML comments (' #') or wrapping"
  end
  raise 'keep description within 1024 characters' if description.size > 1024
  warn "description is #{description.size} chars (target 300)" if description.size > 300
  raise 'remove links and angle brackets from description' if description.match?(/\[\[|\]\(|[<>]/)
  raise 'write the description in third person' if description.match?(/\byou(r)?\b/i)

  trigger = explicit ? 'Use only when ' : 'Use when '
  raise "include '#{trigger}…' in description" unless description.include?(trigger)
end

def check_skill(dir)
  name = File.basename(dir)
  text = File.read(File.join(dir, 'SKILL.md'), encoding: 'UTF-8')
  match = text.match(/\A---\n(.*?)^---\n(.*)\z/m)
  raise 'enclose YAML frontmatter in --- lines' unless match
  source, body = match.captures
  raise 'add instructions below the frontmatter' if body.strip.empty?
  raise 'move details into references/ to keep the body within 24,000 bytes' if body.bytesize > 24_000

  data = mapping(source)
  unknown = data.keys - FIELDS
  raise "remove unsupported frontmatter fields #{unknown.join(', ')}" unless unknown.empty?
  raise "name must match directory #{name}" unless data['name'] == name
  raise 'use at most 64 lowercase letters, digits and single hyphens' unless name.size <= 64 && name.match?(/\A[a-z0-9]+(-[a-z0-9]+)*\z/)
  raise 'supply a license' unless data['license'].is_a?(String) && !data['license'].strip.empty?

  metadata = data['metadata']
  unless metadata.is_a?(Hash) && metadata.all? { |k, v| k.is_a?(String) && v.is_a?(String) }
    raise 'use a metadata mapping with string keys and values'
  end
  raise 'supply metadata.author' if metadata['author'].to_s.strip.empty?
  version = metadata['version'].to_s
  unless version.match?(/\A\d+\.\d+\.\d+\z/) && source.lines.any? { |line| line.chomp == %(  version: "#{version}") }
    raise 'set metadata.version to a double-quoted semver'
  end

  explicit = EXPLICIT.include?(name)
  check_description(source, data['description'], explicit)
  config = File.join(dir, 'agents/openai.yaml')
  if explicit
    unless data['disable-model-invocation'] == true && source.lines.include?("disable-model-invocation: true\n")
      raise 'explicit-only skill needs disable-model-invocation: true'
    end
    unless File.file?(config) && mapping(File.read(config)).dig('policy', 'allow_implicit_invocation') == false
      raise 'set policy.allow_implicit_invocation to false in agents/openai.yaml'
    end
  elsif data.key?('disable-model-invocation') || File.exist?(config)
    raise 'reserve invocation switches for explicit-only skills'
  end
rescue Psych::SyntaxError => e
  raise "invalid YAML at line #{e.line} (#{e.problem}). Avoid ': ' in plain descriptions"
end

begin
  check_skill(ARGV.fetch(0))
rescue StandardError => e
  abort e.message
end
