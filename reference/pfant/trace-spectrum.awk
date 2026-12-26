/^[[:space:]]*real\*8 fn\(MAX_DTOT\)[[:space:]]*$/ {
    block_declarations++
    print
    print "    integer block_trace_unit"
    next
}
/^[[:space:]]*call selekfh\(\)[[:space:]]*$/ {
    block_sites++
    print
    print "      if (ikey.eq.1) then"
    print "        open(newunit=block_trace_unit, file='blocks.trace', status='replace')"
    print "        write(block_trace_unit, *) ikeytot"
    print "      else"
    print "        open(newunit=block_trace_unit, file='blocks.trace', status='old', position='append')"
    print "      end if"
    print "      write(block_trace_unit, '(i8,2es26.17e3)') m_dtot, m_lzero, m_lfin"
    print "      do d=1,m_dtot"
    print "        write(block_trace_unit, '(4es26.17e3)') m_lambda(d), selekfh_fcont(d), selekfh_fl(d), &"
    print "          (selekfh_fl(d)*10.**5)/(selekfh_fcont(d)*10.**5)"
    print "      end do"
    print "      close(block_trace_unit)"
    next
}
/^[[:space:]]*subroutine selekfh\(\)[[:space:]]*$/ {
    routines++
    print
    print "    integer trace_unit, hydrogen_trace_unit, atomic_trace_unit, molecular_trace_unit"
    print "    real*8 trace_atomic(MAX_MODELES_NTOT), trace_molecular(MAX_MODELES_NTOT)"
    next
}
/kap\(n\) = kappa\+kappam\+kci\(n\)/ {
    opacity_sites++
    print
    print "        trace_atomic(n) = kappa"
    print "        trace_molecular(n) = kappam"
    next
}
/selekfh_fcont\(d\) = flin1\(kci, bi, modele%nh, modele%ntot, main_ptdisk, main_mu, config_kik\)/ {
    sites++
    print
    print "      if (d.eq.1) then"
    print "        open(newunit=trace_unit, file='continuum.trace', status='replace')"
    print "        open(newunit=hydrogen_trace_unit, file='hydrogen.trace', status='replace')"
    print "        write(trace_unit, *) modele%ntot, m_dtot"
    print "        write(hydrogen_trace_unit, *) modele%ntot, m_dtot"
    print "        write(trace_unit, '(3es26.17e3)') m_lzero, m_lfin, opa_mass_factor"
    print "        if (atoms_f_nblend.gt.0) then"
    print "          open(newunit=atomic_trace_unit, file='atomic.trace', status='replace')"
    print "          write(atomic_trace_unit, *) modele%ntot, m_dtot, atoms_f_nblend"
    print "          write(atomic_trace_unit, '(es26.17e3)') (sat4_pph(n), sat4_p12c(n), sat4_po(n), n=1,modele%ntot)"
    print "          do k=1,atoms_f_nblend"
    print "            write(atomic_trace_unit, '(es26.17e3)') atoms_f_lambda(k), atoms_f_zinf(k), &"
    print "              (popadelh_pop(k,n), popadelh_delta(k,n), popadelh_a(k,n), n=1,modele%ntot)"
    print "          end do"
    print "        end if"
    print "        if (km_f_mblend.gt.0) then"
    print "          open(newunit=molecular_trace_unit, file='molecular.trace', status='replace')"
    print "          write(molecular_trace_unit, *) modele%ntot, m_dtot, km_f_mblend"
    print "          do k=1,km_f_mblend"
    print "            write(molecular_trace_unit, *) km_f_molidx(k), km_f_transidx(k)"
    print "            write(molecular_trace_unit, '(es26.17e3)') km_f_lmbdam(k), km_c_gfm(k), &"
    print "              (km_c_pnvj(k,n), n=1,modele%ntot)"
    print "          end do"
    print "        end if"
    print "      end if"
    print "      write(trace_unit, '(es26.17e3)') m_lambda(d), (bk_kcd(d,n), n=1,modele%ntot), &"
    print "        (opa_sca(d,n)*opa_mass_factor, n=1,modele%ntot), (kci(n), n=1,modele%ntot), &"
    print "        (bi(n), n=0,modele%ntot), selekfh_fcont(d)"
    print "      write(hydrogen_trace_unit, '(i2,*(es26.17e3))') &"
    print "        merge(1,0,.not.config_no_h.and.d.ge.hy_dhm.and.d.lt.hy_dhp), m_lambda(d), &"
    print "        (hy_tauh(n,d), n=1,modele%ntot), selekfh_fl(d), &"
    print "        (selekfh_fl(d)*10.**5)/(selekfh_fcont(d)*10.**5)"
    print "      if (atoms_f_nblend.gt.0) then"
    print "        write(atomic_trace_unit, '(es26.17e3)') m_lambda(d), (trace_atomic(n), n=1,modele%ntot), &"
    print "          selekfh_fl(d), (selekfh_fl(d)*10.**5)/(selekfh_fcont(d)*10.**5)"
    print "      end if"
    print "      if (km_f_mblend.gt.0) then"
    print "        write(molecular_trace_unit, '(es26.17e3)') m_lambda(d), (trace_molecular(n), n=1,modele%ntot), &"
    print "          selekfh_fl(d), (selekfh_fl(d)*10.**5)/(selekfh_fcont(d)*10.**5)"
    print "      end if"
    print "      if (d.eq.m_dtot) then"
    print "        close(trace_unit)"
    print "        close(hydrogen_trace_unit)"
    print "        if (atoms_f_nblend.gt.0) close(atomic_trace_unit)"
    print "        if (km_f_mblend.gt.0) close(molecular_trace_unit)"
    print "      end if"
    next
}
{ print }
END { if (routines != 1 || sites != 1 || opacity_sites != 1 || block_declarations != 1 || block_sites != 1) exit 1 }
