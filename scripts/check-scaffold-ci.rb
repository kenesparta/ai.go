# frozen_string_literal: true

# Check the rendered workflow against the actions that ran this job, then
# pass its tool pins to GitHub Actions so CI exercises the same binaries.
require 'yaml'

def action(steps, name)
  steps.find { |step| step['uses']&.start_with?("#{name}@") } || abort("missing #{name} step")
end

def pin(name, value)
  abort("pin #{name} to a release in the CI template") unless /\Av\d+\.\d+\.\d+\z/.match?(value)
  puts "#{name}=#{value}"
end

workflow = YAML.safe_load(File.read(ARGV.fetch(0)))
runner = YAML.safe_load(File.read(File.expand_path('../.github/workflows/ci.yml', __dir__)))
# YAML 1.1 reads an unquoted 'on' key as true.
events = workflow['on'] || workflow.fetch(true)
%w[pull_request merge_group].each do |event|
  abort("run required checks on #{event}") unless events.key?(event)
end
[runner, workflow].each do |doc|
  doc.fetch('jobs').each_value do |job|
    job.fetch('steps').each do |step|
      uses = step['uses']
      next unless uses && !uses.start_with?('./')

      abort("pin #{uses} by full commit") unless /@[0-9a-f]{40}\z/.match?(uses)
    end
  end
end
tested = runner.fetch('jobs').fetch('scaffold').fetch('steps')
%w[check weekly].each do |job|
  steps = workflow.fetch('jobs').fetch(job).fetch('steps')
  names = %w[actions/checkout actions/setup-go]
  names << 'golangci/golangci-lint-action' if job == 'check'
  names.each do |name|
    expected = action(tested, name).fetch('uses')
    abort("#{job} must use the tested #{expected}") unless action(steps, name)['uses'] == expected
  end
  setup = action(steps, 'actions/setup-go').fetch('with')
  unless setup['go-version-file'] == 'go.mod' && !setup.key?('go-version')
    abort("#{job} must select the toolchain from go.mod")
  end
end

lint = action(workflow.dig('jobs', 'check', 'steps'), 'golangci/golangci-lint-action')
pin('lint', lint.dig('with', 'version'))
pin('govulncheck', workflow.dig('env', 'GOVULNCHECK_VERSION'))
