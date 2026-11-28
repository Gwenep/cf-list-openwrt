#
# cf-list - 把本机公网 IPv4 / IPv6 前缀同步到 Cloudflare 自定义 IP 列表
#
# 本文件是标准的 OpenWrt 包 Makefile，可放入 feed 或 package/ 目录，
# 由 OpenWrt SDK / buildroot 交叉编译，不再需要手工打包 .apk。
#
include $(TOPDIR)/rules.mk

PKG_NAME:=cf-list
PKG_VERSION:=1.0.1
PKG_RELEASE:=4

PKG_LICENSE:=MIT
PKG_MAINTAINER:=cf-list

PKG_BUILD_DEPENDS:=golang/host
PKG_BUILD_PARALLEL:=1
PKG_BUILD_FLAGS:=no-mips16

GO_PKG:=cf-list
# 把包版本注入到二进制里（main.progVersion 必须是 var，不能是 const）
GO_PKG_LDFLAGS_X:=main.progVersion=$(PKG_VERSION)-r$(PKG_RELEASE)

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

# 本包没有外部依赖，用 GOPATH 模式构建最简单可靠（与 dnscrypt-proxy2 等包一致）。
# 注意这两行必须放在 golang-package.mk 之后，否则会被它的默认值覆盖。
GO_PKG_BUILD_VARS+=GO111MODULE=off
GO_MOD_ARGS:=

# 源码就在 ./src，没有 PKG_SOURCE；把它复制到 PKG_BUILD_DIR 供 Go 构建使用
define Build/Prepare
	$(INSTALL_DIR) $(PKG_BUILD_DIR)
	$(CP) ./src/* $(PKG_BUILD_DIR)/
endef

define Package/cf-list
  SECTION:=net
  CATEGORY:=Network
  TITLE:=Sync public IPv4/IPv6 to Cloudflare IP lists
  URL:=https://www.cloudflare.com/
  DEPENDS:=$(GO_ARCH_DEPENDS) +ca-bundle
endef

define Package/cf-list/description
  自动把本机公网 IPv4 和 IPv6 前缀同步到 Cloudflare 自定义 IP 列表。
  内置定时循环（procd 守护），可选安装 luci-app-cf-list 获得网页界面。
endef

define Package/cf-list/conffiles
/etc/config/cf_list
endef

define Package/cf-list/install
	$(call GoPackage/Package/Install/Bin,$(1))

	$(INSTALL_DIR) $(1)/etc/config
	$(INSTALL_CONF) ./files/etc/config/cf_list $(1)/etc/config/cf_list

	$(INSTALL_DIR) $(1)/etc/init.d
	$(INSTALL_BIN) ./files/etc/init.d/cf_list $(1)/etc/init.d/cf_list

	$(INSTALL_DIR) $(1)/usr/libexec/rpcd
	$(INSTALL_BIN) ./files/usr/libexec/rpcd/cf-list $(1)/usr/libexec/rpcd/cf-list
endef

define Package/cf-list/postinst
#!/bin/sh
[ -n "$${IPKG_INSTROOT}" ] && exit 0

# 安装/升级后启用并重启一次，载入新二进制
if [ -x /etc/init.d/cf_list ]; then
	/etc/init.d/cf_list enable
	/etc/init.d/cf_list restart >/dev/null 2>&1
fi

# 新增/更新了 /usr/libexec/rpcd/cf-list（LuCI 用的 ubus 后端），让 rpcd 重新扫描
[ -x /etc/init.d/rpcd ] && /etc/init.d/rpcd reload >/dev/null 2>&1
exit 0
endef

define Package/cf-list/prerm
#!/bin/sh
[ -n "$${IPKG_INSTROOT}" ] && exit 0

if [ -x /etc/init.d/cf_list ]; then
	/etc/init.d/cf_list stop >/dev/null 2>&1
	/etc/init.d/cf_list disable >/dev/null 2>&1
fi
exit 0
endef

$(eval $(call GoBinPackage,cf-list))
$(eval $(call BuildPackage,cf-list))
