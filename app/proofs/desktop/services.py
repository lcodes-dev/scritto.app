"""Stand-ins for a desktop's services, for run.sh: they answer like GNOME's and print what they were asked."""
import asyncio, sys
from dbus_next import Variant
from dbus_next.aio import MessageBus
from dbus_next.service import ServiceInterface, method, signal
from dbus_next import Message, MessageType

told = lambda *what: print("   ", *what, flush=True)
plain = lambda options: {k: v.value for k, v in sorted(options.items())}


class Files(ServiceInterface):
    def __init__(self, bus):
        super().__init__("org.freedesktop.portal.FileChooser")
        self.bus = bus

    def answer(self, options, outcome, uris):
        path = "/org/freedesktop/portal/desktop/request/test/" + options["handle_token"].value

        async def later():
            await asyncio.sleep(0.2)
            await self.bus.send(Message(message_type=MessageType.SIGNAL, path=path, interface="org.freedesktop.portal.Request",
                                        member="Response", signature="ua{sv}", body=[outcome, {"uris": Variant("as", uris)}]))
        asyncio.ensure_future(later())
        return path

    @method()
    def OpenFile(self, parent: "s", title: "s", options: "a{sv}") -> "o":
        told("OpenFile", repr(title), plain(options))
        if "filters" in options:
            names = options["filters"].value[0][0]
            return self.answer(options, 0, ["file:///tmp/b.png"]) if "png" in names else self.answer(options, 1, [])
        return self.answer(options, 0, ["file:///tmp/plan%20%C3%A8.pdf", "file:///tmp/b.png"])

    @method()
    def SaveFile(self, parent: "s", title: "s", options: "a{sv}") -> "o":
        told("SaveFile", repr(title), plain(options))
        return self.answer(options, 0, ["file:///tmp/" + options["current_name"].value])


class Notifications(ServiceInterface):
    def __init__(self):
        super().__init__("org.freedesktop.Notifications")

    @method()
    def GetCapabilities(self) -> "as":
        return ["body", "body-markup", "actions"]

    @method()
    def Notify(self, app: "s", replaces: "u", icon: "s", title: "s", body: "s", actions: "as", hints: "a{sv}", time: "i") -> "u":
        told("Notify", [app, replaces, icon, title, body, actions, plain(hints), time])
        asyncio.get_running_loop().call_later(0.2, self.ActionInvoked)
        return 41

    @signal()
    def ActionInvoked(self) -> "us":
        return [41, "default"]

    @method()
    def CloseNotification(self, number: "u"):
        told("CloseNotification", number)


class FileManager(ServiceInterface):
    def __init__(self):
        super().__init__("org.freedesktop.FileManager1")

    @method()
    def ShowItems(self, uris: "as", startup: "s"):
        told("ShowItems", uris)


async def main():
    bus = await MessageBus().connect()
    for path, service in (("/org/freedesktop/portal/desktop", Files(bus)), ("/org/freedesktop/Notifications", Notifications()),
                          ("/org/freedesktop/FileManager1", FileManager())):
        bus.export(path, service)
    for name in ("org.freedesktop.portal.Desktop", "org.freedesktop.Notifications", "org.freedesktop.FileManager1"):
        await bus.request_name(name)

    def badge(m):
        if m.interface == "com.canonical.Unity.LauncherEntry": told("LauncherEntry", m.body[0], plain(m.body[1]))
    bus.add_message_handler(badge)
    await bus.call(Message(destination="org.freedesktop.DBus", path="/org/freedesktop/DBus", interface="org.freedesktop.DBus", member="AddMatch",
                           signature="s", body=["type='signal',interface='com.canonical.Unity.LauncherEntry'"]))
    print("ready", flush=True)
    await bus.wait_for_disconnect()

asyncio.run(main())
