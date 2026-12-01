//go:build windows

package winutil

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"github.com/yusufpapurcu/wmi"
)

// WMIQuery exécute une requête WQL dans l'espace de noms donné (vide =
// root\cimv2) et remplit dst (pointeur sur tranche de structures).
func WMIQuery(namespace, query string, dst any) error {
	if namespace == "" {
		return wmi.Query(query, dst)
	}
	return wmi.QueryNamespace(query, dst, namespace)
}

// withWMI ouvre une connexion SWbemServices sur un fil système verrouillé.
func withWMI(namespace string, fn func(svc *ole.IDispatch) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		var oe *ole.OleError
		if !errors.As(err, &oe) || (oe.Code() != 1 && oe.Code() != 0x80010106) {
			return err
		}
	} else {
		defer ole.CoUninitialize()
	}
	unk, err := oleutil.CreateObject("WbemScripting.SWbemLocator")
	if err != nil {
		return err
	}
	defer unk.Release()
	loc, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer loc.Release()
	if namespace == "" {
		namespace = `root\cimv2`
	}
	res, err := oleutil.CallMethod(loc, "ConnectServer", nil, namespace)
	if err != nil {
		return err
	}
	svc := res.ToIDispatch()
	defer svc.Release()
	return fn(svc)
}

// WMIDeleteInstance supprime une instance WMI désignée par son chemin
// (ex. Win32_UserProfile.SID='S-1-5-21-…').
func WMIDeleteInstance(namespace, path string) error {
	return withWMI(namespace, func(svc *ole.IDispatch) error {
		res, err := oleutil.CallMethod(svc, "Get", path)
		if err != nil {
			return err
		}
		obj := res.ToIDispatch()
		defer obj.Release()
		_, err = oleutil.CallMethod(obj, "Delete_")
		return err
	})
}

// WMIExecMethod appelle une méthode WMI (statique sur une classe ou sur une
// instance) et renvoie les propriétés de sortie demandées.
func WMIExecMethod(namespace, path, method string, in map[string]any, outProps ...string) (map[string]any, error) {
	out := map[string]any{}
	err := withWMI(namespace, func(svc *ole.IDispatch) error {
		res, err := oleutil.CallMethod(svc, "Get", path)
		if err != nil {
			return err
		}
		obj := res.ToIDispatch()
		defer obj.Release()
		var inParams *ole.IDispatch
		if len(in) > 0 {
			cls := obj
			mres, err := oleutil.GetProperty(cls, "Methods_")
			if err != nil {
				return err
			}
			methods := mres.ToIDispatch()
			defer methods.Release()
			mm, err := oleutil.CallMethod(methods, "Item", method)
			if err != nil {
				return err
			}
			m := mm.ToIDispatch()
			defer m.Release()
			ip, err := oleutil.GetProperty(m, "InParameters")
			if err != nil {
				return err
			}
			ipd := ip.ToIDispatch()
			defer ipd.Release()
			sp, err := oleutil.CallMethod(ipd, "SpawnInstance_")
			if err != nil {
				return err
			}
			inParams = sp.ToIDispatch()
			defer inParams.Release()
			for k, v := range in {
				if _, err := oleutil.PutProperty(inParams, k, v); err != nil {
					return fmt.Errorf("paramètre %s : %w", k, err)
				}
			}
		}
		var r *ole.VARIANT
		if inParams != nil {
			r, err = oleutil.CallMethod(obj, "ExecMethod_", method, inParams)
		} else {
			r, err = oleutil.CallMethod(obj, "ExecMethod_", method)
		}
		if err != nil {
			return err
		}
		outObj := r.ToIDispatch()
		if outObj == nil {
			return nil
		}
		defer outObj.Release()
		for _, p := range append([]string{"ReturnValue"}, outProps...) {
			if v, err := oleutil.GetProperty(outObj, p); err == nil {
				out[p] = v.Value()
			}
		}
		return nil
	})
	return out, err
}

// ReturnCode extrait ReturnValue d'un résultat WMIExecMethod.
func ReturnCode(out map[string]any) int64 {
	switch v := out["ReturnValue"].(type) {
	case int32:
		return int64(v)
	case int64:
		return v
	case uint32:
		return int64(v)
	case int:
		return int64(v)
	}
	return 0
}
