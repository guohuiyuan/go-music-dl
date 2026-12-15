//go:build android

package main

import (
	"log"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
	"github.com/guohuiyuan/go-music-dl/internal/web"
)

func init() {
	web.RegisterMobileDirectoryOpener(func(dir string) bool {
		err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
			ctx := jni.Object(app.AppContext())
			class, err := loadMusicDLJavaClass(env, ctx, "org.gioui.MusicDLWebViewSupport")
			if err != nil {
				return err
			}
			method := jni.GetStaticMethodID(env, class, "openMusicDirectory", "(Landroid/content/Context;Ljava/lang/String;)V")
			return jni.CallStaticVoidMethod(env, class, method, jni.Value(ctx), jni.Value(jni.JavaString(env, dir)))
		})
		if err != nil {
			log.Printf("open music directory: %v", err)
		}
		return err == nil
	})
}
