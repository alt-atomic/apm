"""Read the test inputs through the installed libappstream."""
import json
import sys

import gi

gi.require_version("AppStream", "1.0")
from gi.repository import AppStream


def lookup(directory, ids):
    pool = AppStream.Pool.new()
    pool.set_load_std_data_locations(False)
    pool.set_locale("C")
    pool.add_extra_data_location(directory, AppStream.FormatStyle.CATALOG)
    pool.load(None)
    return {
        cid: [
            c.get_name() for c in pool.get_components_by_id(cid).as_array()
            if c.get_kind() == AppStream.ComponentKind.OPERATING_SYSTEM
        ]
        for cid in ids
    }


def localized_fields(style, locale):
    metadata = AppStream.Metadata.new()
    metadata.set_format_style(getattr(AppStream.FormatStyle, style.upper()))
    metadata.set_locale(locale)
    data = sys.stdin.buffer.read()
    metadata.parse_data(data.decode(), len(data), AppStream.FormatKind.XML)
    component = metadata.get_component()
    return [component.get_name(), component.get_summary(), component.get_description()]


if sys.argv[1] == "os-id":
    result = AppStream.SystemInfo.new().get_os_cid()
elif sys.argv[1] == "lookup":
    result = lookup(sys.argv[2], sys.argv[3:])
elif sys.argv[1] == "fields":
    result = localized_fields(*sys.argv[2:])
else:
    raise ValueError(sys.argv[1])
json.dump(result, sys.stdout, ensure_ascii=False)
