#
# luci-app-cf-list - cf-list 的 LuCI 网页界面
#
# 标准 LuCI 应用包：界面放在 htdocs/，菜单和 ACL 放在 root/。
# ubus 后端 /usr/libexec/rpcd/cf-list 由主包 cf-list 提供。
# 由 OpenWrt SDK 配合 feeds/luci/luci.mk 构建。
#
include $(TOPDIR)/rules.mk

PKG_NAME:=luci-app-cf-list
PKG_VERSION:=1.0.1
PKG_RELEASE:=3

PKG_LICENSE:=MIT
PKG_MAINTAINER:=cf-list

LUCI_TITLE:=LuCI app for cf-list (Cloudflare IP list sync)
LUCI_DESCRIPTION:=Web interface to configure cf-list, run checks/updates and view logs.
LUCI_DEPENDS:=+cf-list +luci-base
LUCI_PKGARCH:=all

include $(TOPDIR)/feeds/luci/luci.mk

# luci.mk 已定义 Package/install、默认 postinst 和 BuildPackage，这里不需要再写。
#
# 下面这行是 OpenWrt feeds 扫描器（include/scan.mk 里的 grep）识别的标记，
# 少了它 `scripts/feeds install` 会静默跳过本包，编译时报
# "No rule to make target 'package/luci-app-cf-list/compile'"。不要删。
# call BuildPackage - OpenWrt buildroot signature
