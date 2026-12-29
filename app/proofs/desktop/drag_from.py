"""A window from which files can be dragged, as from a file manager: drag_from.py FILE..."""
import sys
import gi
gi.require_version("Gdk", "3.0")
gi.require_version("Gtk", "3.0")
from gi.repository import Gdk, Gtk, GLib

window = Gtk.Window(title="Files")
label = Gtk.EventBox()
label.add(Gtk.Label(label="files"))
window.add(label)
window.set_default_size(120, 120)
label.drag_source_set(Gdk.ModifierType.BUTTON1_MASK, [], Gdk.DragAction.COPY)
label.drag_source_add_uri_targets()
label.connect("drag-data-get", lambda w, c, data, i, t: data.set_uris([GLib.filename_to_uri(p) for p in sys.argv[1:]]))
label.connect("drag-end", lambda *_: print("dragged", flush=True))
label.connect("drag-failed", lambda *_: print("refused", flush=True))
window.connect("destroy", Gtk.main_quit)
window.show_all()
Gtk.main()
