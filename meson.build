project('apm', ['c', 'cpp', 'vala'],
  version: '0.10.0.rc',
  meson_version: '>= 1.0.0',
  default_options: [
    'warning_level=2',
    'werror=false',
    'cpp_std=c++17',
  ],
)

libversion = meson.project_version().replace('.rc', '')
version_parts = libversion.split('.')
soversion = version_parts[0] == '0' ? '.'.join(version_parts.slice(0, 2)) : version_parts[0]

pkgconfig = import('pkgconfig')
i18n = import('i18n')

go_root = run_command('printenv', 'GOROOT', check: false)
go_bin = go_root.returncode() != 0 ? find_program('go') : find_program(join_paths(go_root.stdout().strip(), 'bin', 'go'))

version = run_command(
  'sh',
  meson.current_source_dir() + '/scripts/get-version.sh',
  meson.project_version(),
  check: false
).stdout()

cpp = meson.get_compiler('cpp')
apt_lib = cpp.find_library('apt-pkg', dirs: ['/usr/lib64', '/usr/lib'], required: true)
apt_inc = include_directories('/usr/include/apt-pkg')
apt_dep = declare_dependency(include_directories: apt_inc, dependencies: [apt_lib])

SERVICE_ID = 'org.altlinux.APM'

grpconfdir = get_option('datadir') / meson.project_name() / 'grpconf.d'
varapmdir = get_option('localstatedir') / 'lib' / meson.project_name()
confapmdir = get_option('sysconfdir') / meson.project_name()
varcacheapmdir = get_option('localstatedir') / 'cache' / meson.project_name()

COMMAND_PREFIX = ''
PROFILE = get_option('profile')
LOCALES_DIR = get_option('prefix') / get_option('localedir')
DBSQL_FILEPATH = varapmdir / meson.project_name() + '.db'
CONTAINERFILE_FILEPATH = varcacheapmdir / 'Containerfile'
IMAGE_FILEPATH = confapmdir / 'image.yml'
RESOURCES_FILEPATH = confapmdir / 'resources'

constants = [
  ['altlinux.space/alt-atomic/apm/internal/common/app.BuildCommandPrefix', COMMAND_PREFIX],
  ['altlinux.space/alt-atomic/apm/internal/common/app.BuildEnvironment', PROFILE],
  ['altlinux.space/alt-atomic/apm/internal/common/app.BuildPathLocales', LOCALES_DIR],
  ['altlinux.space/alt-atomic/apm/internal/common/app.BuildPathDBSQLSystem', DBSQL_FILEPATH],
  ['altlinux.space/alt-atomic/apm/internal/common/app.BuildPathContainerFile', CONTAINERFILE_FILEPATH],
  ['altlinux.space/alt-atomic/apm/internal/common/app.BuildPathImageFile', IMAGE_FILEPATH],
  ['altlinux.space/alt-atomic/apm/internal/common/app.BuildPathResourcesDir', RESOURCES_FILEPATH],
  ['altlinux.space/alt-atomic/apm/internal/common/app.BuildVersion', version],
]

ldflags = []
foreach constant : constants
  ldflags += '-X \'@0@=@1@\''.format(constant[0], constant[1])
endforeach

subdir('po')
subdir('data')
subdir('lib')
subdir('tests')

if get_option('documentation')
  subdir('doc')
endif

install_emptydir(grpconfdir)
install_emptydir(confapmdir / 'grpconf.d')
install_emptydir(varapmdir)
install_emptydir(varcacheapmdir)
install_emptydir(confapmdir)

custom_target(
  'go-build',
  build_by_default: true,
  build_always_stale: true,
  output: meson.project_name(),
  console: true,
  install: true,
  install_dir: get_option('bindir'),
  command: [
    go_bin,
    '-C', meson.current_source_dir(),
    'build', '-v',
    '-ldflags', ' '.join(ldflags),
    '-o', meson.current_build_dir() / '@OUTPUT@',
    './cmd/apm'
  ],
  env: [
    'CGO_ENABLED=1',
  ]
)
